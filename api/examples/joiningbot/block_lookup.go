package joiningbot

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

type blockDefinition struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	MinStateID  int    `json:"minStateId"`
	MaxStateID  int    `json:"maxStateId"`
	BoundingBox string `json:"boundingBox"`
}

type protocolFile struct {
	Blocks     []blockDefinition `json:"blocks"`
	Collisions struct {
		Blocks map[string]json.RawMessage `json:"blocks"`
		Shapes map[string][][]float64     `json:"shapes"`
	} `json:"collisions"`
}

type stateRange struct {
	min int
	max int
	def blockDefinition
}

type blockLookup struct {
	ranges          []stateRange
	collisionBlocks map[string]json.RawMessage
	collisionShapes map[string][][]float64
}

var (
	blockLookupCache   = map[int]*blockLookup{}
	blockLookupCacheMu sync.Mutex
)

func loadBlockLookup(protocolVersion int) (*blockLookup, error) {
	blockLookupCacheMu.Lock()
	defer blockLookupCacheMu.Unlock()

	if cached := blockLookupCache[protocolVersion]; cached != nil {
		return cached, nil
	}

	path := filepath.Join("api", "protocol", fmt.Sprintf("%d.json", protocolVersion))
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read protocol file %s: %w", path, err)
	}

	var parsed protocolFile
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("parse protocol file %s: %w", path, err)
	}

	ranges := make([]stateRange, 0, len(parsed.Blocks))
	for _, b := range parsed.Blocks {
		if b.MaxStateID < b.MinStateID {
			continue
		}
		ranges = append(ranges, stateRange{
			min: b.MinStateID,
			max: b.MaxStateID,
			def: b,
		})
	}

	sort.Slice(ranges, func(i, j int) bool {
		return ranges[i].min < ranges[j].min
	})

	lookup := &blockLookup{
		ranges:          ranges,
		collisionBlocks: parsed.Collisions.Blocks,
		collisionShapes: parsed.Collisions.Shapes,
	}
	blockLookupCache[protocolVersion] = lookup
	return lookup, nil
}

func (l *blockLookup) getNameFromStateID(stateID int) string {
	if l == nil || len(l.ranges) == 0 {
		return ""
	}
	i := sort.Search(len(l.ranges), func(i int) bool {
		return l.ranges[i].min > stateID
	})
	if i == 0 {
		return ""
	}
	candidate := l.ranges[i-1]
	if stateID >= candidate.min && stateID <= candidate.max {
		return candidate.def.Name
	}
	return ""
}

func (l *blockLookup) getDisplayNameFromStateID(stateID int) string {
	if l == nil || len(l.ranges) == 0 {
		return ""
	}
	i := sort.Search(len(l.ranges), func(i int) bool {
		return l.ranges[i].min > stateID
	})
	if i == 0 {
		return ""
	}
	candidate := l.ranges[i-1]
	if stateID >= candidate.min && stateID <= candidate.max {
		return candidate.def.DisplayName
	}
	return ""
}

func (l *blockLookup) findRangeByStateID(stateID int) (stateRange, bool) {
	if l == nil || len(l.ranges) == 0 {
		return stateRange{}, false
	}
	i := sort.Search(len(l.ranges), func(i int) bool {
		return l.ranges[i].min > stateID
	})
	if i == 0 {
		return stateRange{}, false
	}
	candidate := l.ranges[i-1]
	if stateID < candidate.min || stateID > candidate.max {
		return stateRange{}, false
	}
	return candidate, true
}

func (l *blockLookup) getHighestYOffsetFromStateID(stateID int) float64 {
	rng, ok := l.findRangeByStateID(stateID)
	if !ok {
		return 0
	}
	if rng.def.BoundingBox == "empty" {
		return 0
	}
	rawShapeSelector, ok := l.collisionBlocks[rng.def.Name]
	if !ok {
		rawShapeSelector, ok = l.collisionBlocks[fmt.Sprintf("%d", rng.def.ID)]
	}
	if !ok {
		return 0
	}

	var shapeIDs []int
	var singleID int
	if err := json.Unmarshal(rawShapeSelector, &singleID); err == nil {
		shapeIDs = []int{singleID}
	} else {
		var perState []int
		if err := json.Unmarshal(rawShapeSelector, &perState); err != nil {
			return 0
		}
		idx := stateID - rng.min
		if idx < 0 || idx >= len(perState) {
			return 0
		}
		shapeIDs = []int{perState[idx]}
	}

	maxY := 0.0
	for _, shapeID := range shapeIDs {
		boxes, ok := l.collisionShapes[fmt.Sprintf("%d", shapeID)]
		if !ok {
			continue
		}
		for _, box := range boxes {
			if len(box) < 5 {
				continue
			}
			if box[4] > maxY {
				maxY = box[4]
			}
		}
	}
	return maxY
}
