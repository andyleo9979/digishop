package usecase

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows/registry"
)

const (
	windowsRunPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	appName        = "AffiliateClickBot"
)

type AutoStartManager struct{}

func NewAutoStartManager() *AutoStartManager {
	return &AutoStartManager{}
}

func (a *AutoStartManager) Enable() error {
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("get executable path: %w", err)
	}
	
	k, _, err := registry.CreateKey(registry.CURRENT_USER, windowsRunPath, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return fmt.Errorf("open registry key: %w", err)
	}
	defer k.Close()
	
	// Add --minimized flag to start minimized to tray
	value := `"` + exePath + `" --minimized`
	if err := k.SetStringValue(appName, value); err != nil {
		return fmt.Errorf("set registry value: %w", err)
	}
	
	return nil
}

func (a *AutoStartManager) Disable() error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, windowsRunPath, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return fmt.Errorf("open registry key: %w", err)
	}
	defer k.Close()
	
	err = k.DeleteValue(appName)
	if err == registry.ErrNotExist {
		return nil
	}
	if err != nil {
		return fmt.Errorf("delete registry value: %w", err)
	}
	return nil
}

func (a *AutoStartManager) IsEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, windowsRunPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	
	_, _, err = k.GetStringValue(appName)
	return err == nil
}

func (a *AutoStartManager) GetExecutablePath() string {
	exePath, _ := os.Executable()
	return exePath
}