package translator

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

type packetEntry struct {
	Protocol string   `json:"protocol"`
	Build    []string `json:"build"`
}

type packetDirections struct {
	Out map[string]packetEntry `json:"out"`
	In  map[string]packetEntry `json:"in"`
}

type protocolPackets struct {
	Status        packetDirections `json:"status"`
	Login         packetDirections `json:"login"`
	Configuration packetDirections `json:"configuration"`
	Play          packetDirections `json:"play"`
}

type versionCache struct {
	byName map[string]map[string]map[string]int
	byID   map[string]map[string]map[int]string
}

var (
	cacheMu sync.Mutex
	cache   = map[int]*versionCache{}
)

type compatEntry struct {
	Versions []int    `json:"versions"`
	Build    []string `json:"build"`
}

var (
	compatOnce sync.Mutex
	compat     map[string]map[string]map[string][]compatEntry
	compatErr  error
)

func loadCompatibility() (map[string]map[string]map[string][]compatEntry, error) {
	compatOnce.Lock()
	defer compatOnce.Unlock()
	if compat != nil || compatErr != nil {
		return compat, compatErr
	}

	filePath := resolveDataPath("api", "protocol", "compatibility.json")
	raw, err := os.ReadFile(filePath)
	if err != nil {
		compatErr = err
		return nil, err
	}

	var parsed map[string]map[string]map[string][]compatEntry
	if err := json.Unmarshal(raw, &parsed); err != nil {
		compatErr = err
		return nil, err
	}

	compat = parsed
	return compat, nil
}

// FindCompatibilityEntry finds the compatibility entry group for a packet name and a
// supportedProtocol (e.g. 774). It returns the matched compatEntry and true if found.
func FindCompatibilityEntry(packetName string, supportedProtocol int, state string, direction string) (*compatEntry, bool) {
	c, err := loadCompatibility()
	if err != nil {
		return nil, false
	}

	stateMap, ok := c[state]
	if !ok {
		return nil, false
	}
	dirMap, ok := stateMap[direction]
	if !ok {
		return nil, false
	}
	entries, ok := dirMap[packetName]
	if !ok {
		return nil, false
	}
	for _, e := range entries {
		for _, v := range e.Versions {
			if v == supportedProtocol {
				return &e, true
			}
		}
	}
	return nil, false
}

func StringToProtocol(name string, version int, state string, direction string) int {
	v, err := loadVersion(version)
	if err != nil {
		return -1
	}

	if protocol, ok := v.byName[state][direction][name]; ok {
		return protocol
	}

	return -1
}

func ProtocolToString(protocol int, version int, state string, direction string) string {
	v, err := loadVersion(version)
	if err != nil {
		return ""
	}

	if name, ok := v.byID[state][direction][protocol]; ok {
		return name
	}

	return ""
}

func loadVersion(version int) (*versionCache, error) {
	cacheMu.Lock()
	defer cacheMu.Unlock()

	if cached, ok := cache[version]; ok {
		return cached, nil
	}

	filePath := resolveDataPath("api", "protocol", fmt.Sprintf("%d.json", version))
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	var parsed protocolPackets
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}

	byName := map[string]map[string]map[string]int{
		"status": {
			"out": {},
			"in":  {},
		},
		"login": {
			"out": {},
			"in":  {},
		},
		"configuration": {
			"out": {},
			"in":  {},
		},
		"play": {
			"out": {},
			"in":  {},
		},
	}
	byID := map[string]map[string]map[int]string{
		"status": {
			"out": {},
			"in":  {},
		},
		"login": {
			"out": {},
			"in":  {},
		},
		"configuration": {
			"out": {},
			"in":  {},
		},
		"play": {
			"out": {},
			"in":  {},
		},
	}

	sectionPackets := map[string]packetDirections{
		"status":        parsed.Status,
		"login":         parsed.Login,
		"configuration": parsed.Configuration,
		"play":          parsed.Play,
	}
	for section, directions := range sectionPackets {
		for direction, packets := range map[string]map[string]packetEntry{
			"out": directions.Out,
			"in":  directions.In,
		} {
			for packetName, packet := range packets {
				protocolID, err := parseProtocol(packet.Protocol)
				if err != nil {
					continue
				}
				byName[section][direction][packetName] = protocolID
				byID[section][direction][protocolID] = packetName
			}
		}
	}

	cached := &versionCache{
		byName: byName,
		byID:   byID,
	}
	cache[version] = cached
	return cached, nil
}

func resolveDataPath(parts ...string) string {
	if len(parts) == 0 {
		return ""
	}
	if exe, err := os.Executable(); err == nil {
		if dir := filepath.Dir(exe); dir != "" {
			return filepath.Join(append([]string{dir}, parts...)...)
		}
	}
	return filepath.Join(parts...)
}

func parseProtocol(value string) (int, error) {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "0x")
	value = strings.TrimPrefix(value, "0X")
	parsed, err := strconv.ParseInt(value, 16, 32)
	if err != nil {
		return 0, err
	}
	return int(parsed), nil
}
