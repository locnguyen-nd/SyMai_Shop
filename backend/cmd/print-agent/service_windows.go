//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const serviceName = "SymaiPrintAgent"

type winService struct{ cfg config }

func (w *winService) Execute(_ []string, req <-chan svc.ChangeRequest, st chan<- svc.Status) (bool, uint32) {
	st <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		exe, _ := os.Executable()
		f, err := os.OpenFile(filepath.Join(filepath.Dir(exe), "agent.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return
		}
		defer f.Close()
		runAgent(ctx, w.cfg, f)
	}()
	st <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for c := range req {
		switch c.Cmd {
		case svc.Interrogate:
			st <- c.CurrentStatus
		case svc.Stop, svc.Shutdown:
			st <- svc.Status{State: svc.StopPending}
			cancel()
			select {
			case <-done:
			case <-time.After(10 * time.Second):
			}
			return false, 0
		}
	}
	cancel()
	return false, 0
}

// runAsService chạy dưới Service Control Manager nếu được khởi động bởi nó.
func runAsService(cfg config) (bool, error) {
	isSvc, err := svc.IsWindowsService()
	if err != nil || !isSvc {
		return false, nil
	}
	return true, svc.Run(serviceName, &winService{cfg: cfg})
}

func serviceControl(action string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if action == "install" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		s, err := m.CreateService(serviceName, exe, mgr.Config{DisplayName: "Sy Mai Print Agent", StartType: mgr.StartAutomatic,
			Description: "Kéo job in hóa đơn từ server và gửi tới máy in mạng"})
		if err != nil {
			return err
		}
		defer s.Close()
		fmt.Println("đã cài service", serviceName, "- cấu hình đọc từ config.json cạnh file .exe; chạy: print-agent start")
		return nil
	}
	s, err := m.OpenService(serviceName)
	if err != nil {
		return err
	}
	defer s.Close()
	switch action {
	case "uninstall":
		return s.Delete()
	case "start":
		return s.Start()
	default:
		_, err := s.Control(svc.Stop)
		return err
	}
}
