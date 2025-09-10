package netmon

import (
	"context"
	
	"time"

	"github.com/Erik142/netmon/internal/web"
	"github.com/Ullaakut/nmap/v2"
	"github.com/sirupsen/logrus"
)

// Monitor holds the configuration for the LAN-Lurker.
type Monitor struct {
	Subnets      []string
	SseBroker    *web.SSEBroker
	trackedHosts map[string]*Host
}

type Host struct {
	Info      HostInfo
	FirstSeen time.Time
	LastSeen  time.Time
}

// NewMonitor creates a new Monitor.
func NewMonitor(subnets []string, sseBroker *web.SSEBroker) (*Monitor, error) {
	return &Monitor{
		Subnets:      subnets,
		SseBroker:    sseBroker,
		trackedHosts: make(map[string]*Host),
	}, nil
}

// Run starts the LAN-Lurker.
func (m *Monitor) Run(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.scanAndPublish()
		}
	}
}

type HostInfo struct {
	IP     string `json:"ip"`
	MAC    string `json:"mac"`
	Vendor string `json:"vendor"`
	Uptime int64  `json:"uptime"`
}

func (m *Monitor) scanAndPublish() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	scanner, err := nmap.NewScanner(
		nmap.WithContext(ctx),
		nmap.WithTargets(m.Subnets...),
		nmap.WithPingScan(),
		nmap.WithCustomArguments("-n"),
		nmap.WithMaxRTTTimeout(200*time.Millisecond),
	)
	if err != nil {
		logrus.Errorf("Error creating nmap scanner: %v", err)
		return
	}

	result, warnings, err := scanner.Run()
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			logrus.Warnf("Nmap scan timed out after 5 seconds")
			return
		}
		logrus.Errorf("Error running nmap scan: %v", err)
		return
	}

	if warnings != nil {
		logrus.Warnf("Nmap warnings: %v", warnings)
	}

	now := time.Now()
	seenMacs := make(map[string]bool)

	for _, host := range result.Hosts {
		var hostInfo HostInfo
		for _, addr := range host.Addresses {
			if addr.AddrType == "ipv4" {
				hostInfo.IP = addr.Addr
			}
			if addr.AddrType == "mac" {
				hostInfo.MAC = addr.Addr
				hostInfo.Vendor = addr.Vendor
			}
		}

		if hostInfo.MAC != "" {
			if hostInfo.Vendor == "" {
				hostInfo.Vendor = "Unknown"
			}
			seenMacs[hostInfo.MAC] = true
			if _, ok := m.trackedHosts[hostInfo.MAC]; !ok {
				m.trackedHosts[hostInfo.MAC] = &Host{
					Info:      hostInfo,
					FirstSeen: now,
					LastSeen:  now,
				}
			} else {
				m.trackedHosts[hostInfo.MAC].LastSeen = now
				m.trackedHosts[hostInfo.MAC].Info.IP = hostInfo.IP
			}
		}
	}

	var hostsToPublish []HostInfo
	for mac, host := range m.trackedHosts {
		if !seenMacs[mac] {
			// Host has disappeared
			delete(m.trackedHosts, mac)
			continue
		}

		host.Info.Uptime = int64(now.Sub(host.FirstSeen).Seconds())
		hostsToPublish = append(hostsToPublish, host.Info)
	}

	// Broadcast to SSE clients
	m.SseBroker.BroadcastHosts(hostsToPublish)
	logrus.Infof("Scan complete, broadcasting %d hosts to SSE clients.", len(hostsToPublish))
}
