package browser

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

type HumanBehavior struct {
	ActionStepsMin int
	ActionStepsMax int
}

func NewHumanBehavior(actionStepsMin, actionStepsMax int) *HumanBehavior {
	return &HumanBehavior{
		ActionStepsMin: actionStepsMin,
		ActionStepsMax: actionStepsMax,
	}
}

type Point struct {
	X, Y float64
}

func (h *HumanBehavior) Simulate(page *rod.Page) error {
	steps := rand.Intn(h.ActionStepsMax-h.ActionStepsMin+1) + h.ActionStepsMin
	
	for i := 0; i < steps; i++ {
		h.randomMouseMove(page)
		h.randomScroll(page)
		h.gaussianPause(450, 1150)
	}
	return nil
}

func (h *HumanBehavior) SimulateLight(page *rod.Page) error {
	steps := rand.Intn(2) + 1 // 1-2 light interactions
	for i := 0; i < steps; i++ {
		h.randomMouseMove(page)
		h.randomScroll(page)
		h.gaussianPause(200, 500)
	}
	return nil
}

func (h *HumanBehavior) randomMouseMove(page *rod.Page) {
	// Use fixed viewport size
	width, height := 1366.0, 768.0

	// Generate bezier curve path
	start := Point{
		X: rand.Float64()*(width-200) + 100,
		Y: rand.Float64()*(height-200) + 100,
	}
	end := Point{
		X: rand.Float64()*(width-200) + 100,
		Y: rand.Float64()*(height-200) + 100,
	}
	
	ctrl1 := Point{
		X: start.X + rand.Float64()*200 - 100,
		Y: start.Y + rand.Float64()*200 - 100,
	}
	ctrl2 := Point{
		X: end.X + rand.Float64()*200 - 100,
		Y: end.Y + rand.Float64()*200 - 100,
	}

	pathSteps := rand.Intn(8) + 8 // 8-15 steps
	for i := 0; i <= pathSteps; i++ {
		t := float64(i) / float64(pathSteps)
		point := bezierPoint(start, ctrl1, ctrl2, end, t)
		page.Mouse.MoveTo(proto.Point{X: point.X, Y: point.Y})
		time.Sleep(time.Duration(rand.Intn(30)+20) * time.Millisecond)
	}
}

func (h *HumanBehavior) randomScroll(page *rod.Page) {
	// Random scroll with momentum
	deltaY := rand.Float64()*750 - 300 // -300 to +450
	duration := rand.Intn(1000) + 500  // 500-1500ms
	
	steps := duration / 16 // ~60fps
	if steps < 1 {
		steps = 1
	}
	
	prevEase := 0.0
	for i := 0; i < steps; i++ {
		progress := float64(i+1) / float64(steps)
		// Ease-out quadratic deceleration
		ease := 1 - (1-progress)*(1-progress)
		stepDelta := deltaY * (ease - prevEase)
		prevEase = ease
		page.Mouse.Scroll(0, stepDelta, 1)
		time.Sleep(16 * time.Millisecond)
	}
}

func (h *HumanBehavior) gaussianPause(minMs, maxMs int) {
	mean := float64(minMs+maxMs) / 2
	stdDev := float64(maxMs-minMs) / 6
	delay := rand.NormFloat64()*stdDev + mean
	
	// Clamp to range
	if delay < float64(minMs) {
		delay = float64(minMs)
	}
	if delay > float64(maxMs) {
		delay = float64(maxMs)
	}
	
	time.Sleep(time.Duration(delay) * time.Millisecond)
}

func bezierPoint(p0, p1, p2, p3 Point, t float64) Point {
	mt := 1 - t
	mt2 := mt * mt
	mt3 := mt2 * mt
	t2 := t * t
	t3 := t2 * t
	
	return Point{
		X: mt3*p0.X + 3*mt2*t*p1.X + 3*mt*t2*p2.X + t3*p3.X,
		Y: mt3*p0.Y + 3*mt2*t*p1.Y + 3*mt*t2*p2.Y + t3*p3.Y,
	}
}

func (h *HumanBehavior) ClickElement(page *rod.Page, selector string) error {
	el, err := page.Element(selector)
	if err != nil {
		return err
	}
	
	// Get element bounding rect
	rect, err := el.Eval(`() => this.getBoundingClientRect()`)
	if err != nil {
		return err
	}
	
	// Get value as map using helper
	v := evalToMap(rect)
	if v == nil {
		return nil
	}

	left, okLeft := v["left"].(float64)
	top, okTop := v["top"].(float64)
	width, okWidth := v["width"].(float64)
	height, okHeight := v["height"].(float64)
	if !okLeft || !okTop || !okWidth || !okHeight {
		return fmt.Errorf("invalid element bounding rect: %v", v)
	}

	x := left + rand.Float64()*width
	y := top + rand.Float64()*height
	
	page.Mouse.MoveTo(proto.Point{X: x, Y: y})
	h.gaussianPause(50, 150)
	// Use string "left" for mouse button
	page.Mouse.Click("left", 1)
	h.gaussianPause(100, 300)
	
	return nil
}

func evalToMap(obj *proto.RuntimeRemoteObject) map[string]interface{} {
	if obj == nil {
		return nil
	}
	
	// Use JSON marshal/unmarshal
	data, err := json.Marshal(obj.Value)
	if err != nil {
		return nil
	}
	
	var result map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil
	}
	return result
}