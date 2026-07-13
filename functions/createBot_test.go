package functions

import (
	"reflect"
	"testing"
)

func TestSelectBestPacketHandlerForProtocolUsesExactCompatibleHandler(t *testing.T) {
	handlers := []statePacketHandler{
		{state: "play", packetName: "spawn_entity", supportedVersions: []int{774}},
		{state: "play", packetName: "spawn_entity", supportedVersions: []int{772}},
	}

	selected, ok := selectBestPacketHandlerForProtocol("spawn_entity", "play", 774, handlers)
	if !ok {
		t.Fatalf("expected handler to be selected")
	}
	if !reflect.DeepEqual(selected.supportedVersions, []int{774}) {
		t.Fatalf("expected handler for 774, got %v", selected.supportedVersions)
	}
}

func TestSelectBestPacketHandlerForProtocolUsesClosestFallback(t *testing.T) {
	handlers := []statePacketHandler{
		{state: "play", packetName: "spawn_entity", supportedVersions: []int{774}},
		{state: "play", packetName: "spawn_entity", supportedVersions: []int{772}},
	}

	selected, ok := selectBestPacketHandlerForProtocol("spawn_entity", "play", 766, handlers)
	if !ok {
		t.Fatalf("expected fallback handler to be selected")
	}
	if !reflect.DeepEqual(selected.supportedVersions, []int{772}) {
		t.Fatalf("expected fallback handler for closest version, got %v", selected.supportedVersions)
	}
}
