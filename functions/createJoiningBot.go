package functions

func CreateJoiningBot(ip, port, proxyAddr string, version int, name string) (*Bot, error) {
	bot, err := CreateBot(proxyAddr, ip, port, name, version, 1)
	if err != nil {
		return nil, err
	}

	return bot, nil
}
