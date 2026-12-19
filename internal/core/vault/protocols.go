package vault

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const protocolsFileName = "protocols.json"

// ErrBuiltinProtocol is returned when trying to overwrite or delete a built-in protocol.
var ErrBuiltinProtocol = errors.New("built-in protocol cannot be modified or deleted")

// Protocol defines a reusable QA workflow applied when creating a new vault.
type Protocol struct {
	ID                  string         `json:"id"`
	Name                string         `json:"name"`
	Description         string         `json:"description"`
	BuiltIn             bool           `json:"builtIn"`
	AskSources          bool           `json:"askSources"`
	RequireZeroOpenBugs bool           `json:"requireZeroOpenBugs"`
	Standards           []StandardItem `json:"standards"`
}

// BuiltInProtocols returns the shipped protocols. "game-qa" keeps the
// author's full workflow available while "basic" gives new users a neutral start.
func BuiltInProtocols() []Protocol {
	return []Protocol{
		{
			ID:                  "game-qa",
			Name:                "Game QA",
			Description:         "Sources step, zero-open-bugs gate, and full game release standards.",
			BuiltIn:             true,
			AskSources:          true,
			RequireZeroOpenBugs: true,
			Standards:           DefaultStandards(),
		},
		{
			ID:                  "basic",
			Name:                "Basic",
			Description:         "Neutral starter protocol with a minimal release checklist.",
			BuiltIn:             true,
			AskSources:          false,
			RequireZeroOpenBugs: true,
			Standards: []StandardItem{
				{ID: "smoke-pass", Title: "Smoke tests checked", Subtasks: []StandardSubtask{}},
				{ID: "notes-reviewed", Title: "Bug notes reviewed", Subtasks: []StandardSubtask{}},
			},
		},
	}
}

// LoadProtocols returns built-in protocols followed by user-defined protocols
// stored in <dataDir>/protocols.json.
func LoadProtocols(dataDir string) []Protocol {
	out := BuiltInProtocols()
	b, err := os.ReadFile(filepath.Join(dataDir, protocolsFileName))
	if err != nil {
		return out
	}
	var custom []Protocol
	if err := json.Unmarshal(b, &custom); err != nil {
		return out
	}
	for _, p := range custom {
		p.BuiltIn = false
		p.Standards = normalizeStandards(p.Standards)
		out = append(out, p)
	}
	return out
}

// FindProtocol looks up a protocol by ID across built-in and custom protocols.
func FindProtocol(dataDir, id string) (Protocol, bool) {
	for _, p := range LoadProtocols(dataDir) {
		if p.ID == id {
			return p, true
		}
	}
	return Protocol{}, false
}

// SaveCustomProtocol creates or updates a user-defined protocol in protocols.json.
func SaveCustomProtocol(dataDir string, p Protocol) ([]Protocol, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return nil, fmt.Errorf("protocol name required: %w", ErrInvalidName)
	}

	id := sanitizeStem(p.ID)
	if id == "" {
		id = sanitizeStem(name)
	}
	if id == "" {
		id = "protocol"
	}
	for _, bi := range BuiltInProtocols() {
		if bi.ID == id {
			return nil, fmt.Errorf("%q: %w", id, ErrBuiltinProtocol)
		}
	}

	p.ID = id
	p.Name = name
	p.Description = strings.TrimSpace(p.Description)
	p.BuiltIn = false
	p.Standards = normalizeStandards(p.Standards)

	custom := readCustomProtocols(dataDir)
	updated := false
	for i := range custom {
		if custom[i].ID == id {
			custom[i] = p
			updated = true
			break
		}
	}
	if !updated {
		custom = append(custom, p)
	}

	if err := writeCustomProtocols(dataDir, custom); err != nil {
		return nil, err
	}
	return LoadProtocols(dataDir), nil
}

// DeleteCustomProtocol removes a user-defined protocol by ID.
func DeleteCustomProtocol(dataDir, id string) ([]Protocol, error) {
	for _, bi := range BuiltInProtocols() {
		if bi.ID == id {
			return nil, fmt.Errorf("%q: %w", id, ErrBuiltinProtocol)
		}
	}
	custom := readCustomProtocols(dataDir)
	next := make([]Protocol, 0, len(custom))
	for _, p := range custom {
		if p.ID != id {
			next = append(next, p)
		}
	}
	if err := writeCustomProtocols(dataDir, next); err != nil {
		return nil, err
	}
	return LoadProtocols(dataDir), nil
}

// ApplyProtocolMeta stores the chosen protocol ID and finish-gate preference
// on a newly created vault's .bugvault/vault.json.
func ApplyProtocolMeta(vaultPath, protocolID string, requireZeroOpenBugs bool) error {
	m, err := readMeta(vaultPath)
	if err != nil {
		return err
	}
	m.ProtocolID = protocolID
	m.RequireZeroOpenBugs = &requireZeroOpenBugs
	return writeMeta(vaultPath, m)
}

func readCustomProtocols(dataDir string) []Protocol {
	b, err := os.ReadFile(filepath.Join(dataDir, protocolsFileName))
	if err != nil {
		return []Protocol{}
	}
	var custom []Protocol
	if err := json.Unmarshal(b, &custom); err != nil || custom == nil {
		return []Protocol{}
	}
	return custom
}

func writeCustomProtocols(dataDir string, custom []Protocol) error {
	b, err := json.MarshalIndent(custom, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal protocols: %w", err)
	}
	return writeFileAtomic(filepath.Join(dataDir, protocolsFileName), b, 0o644)
}
