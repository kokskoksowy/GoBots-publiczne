package protocol

var stringToProtocol = map[string]int{
	"1.21.1":  767,
	"1.21.3":  768,
	"1.21.4":  769,
	"1.21.5":  770,
	"1.21.6":  771,
	"1.21.8":  772,
	"1.21.9":  773,
	"1.21.11": 774,
	"26.1.2":  775,
}

var protocolToString = map[int]string{
	767: "1.21.1",
	768: "1.21.3",
	769: "1.21.4",
	770: "1.21.5",
	771: "1.21.6",
	772: "1.21.8",
	773: "1.21.9",
	774: "1.21.11",
	775: "26.1.2",
}

func StringToProtocol(version string) int {
	if protocol, ok := stringToProtocol[version]; ok {
		return protocol
	}

	return -1
}

func ProtocolToString(protocol int) string {
	if version, ok := protocolToString[protocol]; ok {
		return version
	}

	return ""
}
