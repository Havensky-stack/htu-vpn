package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"strconv"
	"strings"

	"golang.org/x/term"

	"EasierConnect/core/gateway"
)

type credentials struct{ Username, Password string }
type vault interface {
	load() ([]byte, error)
	save([]byte) error
	forget() error
}

func promptLogin() (credentials, error) {
	var c credentials
	fmt.Println("首次登录成功后，账号和密码会保存在这台 Mac 的钥匙串中。")
	fmt.Print("学号/工号: ")
	if _, err := fmt.Scanln(&c.Username); err != nil {
		return c, err
	}
	fmt.Print("VPN 密码: ")
	password, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	c.Password = string(password)
	return c, err
}

// The caller invokes the returned callback only after authentication and IP allocation.
func prepareCredentials(store vault, prompt func() (credentials, error)) (credentials, func(), error) {
	var c credentials
	data, err := store.load()
	if err != nil {
		return c, nil, fmt.Errorf("无法读取钥匙串，请检查访问权限: %w", err)
	}
	if data != nil {
		if json.Unmarshal(data, &c) != nil || c.Username == "" || c.Password == "" {
			return credentials{}, nil, errors.New("钥匙串中的 VPN 凭据无效，请先清除后重试")
		}
		return c, func() {}, nil
	}
	c, err = prompt()
	if err != nil {
		return credentials{}, nil, err
	}
	if strings.TrimSpace(c.Username) == "" || c.Password == "" {
		return credentials{}, nil, errors.New("账号和密码不能为空")
	}
	return c, func() {
		data, err := json.Marshal(c)
		if err == nil {
			err = store.save(data)
		}
		if err != nil {
			log.Printf("未能保存到钥匙串 (%v)，本次连接继续", err)
			return
		}
		log.Print("登录凭据已保存到本机钥匙串")
	}, nil
}

func keychainAllowed(host string, port int, bind string) bool {
	ip, _, err := net.SplitHostPort(bind)
	return err == nil && net.ParseIP(ip).IsLoopback() && net.JoinHostPort(host, strconv.Itoa(port)) == gateway.Address
}
