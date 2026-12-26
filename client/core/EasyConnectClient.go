package core

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"

	"gvisor.dev/gvisor/pkg/tcpip/stack"

	"EasierConnect/core/config"
	"EasierConnect/parser"
)

// local socks5 binding
var SocksBind string
var DebugDump bool
var ParseServConfig bool

type EasyConnectClient struct {
	queryConn net.Conn
	clientIp  []byte
	token     *[48]byte
	twfId     string

	rules    config.Rules
	endpoint *EasyConnectEndpoint
	ipStack  *stack.Stack

	server   string
	username string
	password string
}

func NewEasyConnectClient(server string) *EasyConnectClient {
	return &EasyConnectClient{
		server: server,
	}
}

func StartClient(host string, port int, username, password, twfId string) {
	if err := RunClient(host, port, username, password, twfId, nil); err != nil {
		log.Print(err)
	}
}

func runSessions(canLogin bool, session func() error) error {
	err := session()
	if !canLogin || !errors.Is(err, ErrSessionRejected) {
		return err
	}
	log.Printf("%v，正在自动重新登录（仅一次）", err)
	if err = session(); err != nil {
		return fmt.Errorf("自动重登后仍无法维持连接，请手动重新启动: %w", err)
	}
	return nil
}

func RunClient(host string, port int, username, password, twfId string, onLogin func()) error {
	server := net.JoinHostPort(host, fmt.Sprint(port))
	return runSessions(twfId == "" && username != "" && password != "", func() error {
		client := NewEasyConnectClient(server)
		var ip []byte
		var err error
		if twfId != "" {
			ip, err = client.LoginByTwfId(twfId)
		} else {
			ip, err = client.Login(username, password)
			if err == ERR_NEXT_AUTH_SMS || err == ERR_NEXT_AUTH_TOTP {
				sms := err == ERR_NEXT_AUTH_SMS
				if sms {
					fmt.Print("请输入短信验证码: ")
				} else {
					fmt.Print("请输入动态验证码: ")
				}
				var code string
				if _, scanErr := fmt.Scan(&code); scanErr != nil {
					return scanErr
				}
				if sms {
					ip, err = client.AuthSMSCode(code)
				} else {
					ip, err = client.AuthTOTP(code)
				}
			}
		}
		if err != nil {
			return err
		}
		if onLogin != nil {
			onLogin()
			onLogin = nil
		}
		log.Printf("Login success, your IP: %s", net.IP(ip))
		return client.ServeSocks5(SocksBind, DebugDump)
	})
}

func (client *EasyConnectClient) Login(username string, password string) ([]byte, error) {
	client.username = username
	client.password = password

	// Web login part (Get TWFID & ECAgent Token => Final token used in binary stream)
	twfId, err := WebLogin(client.server, client.username, client.password)

	// Store TWFID for AuthSMS
	client.twfId = twfId
	if err != nil {
		return nil, err
	}

	return client.LoginByTwfId(twfId)
}

func (client *EasyConnectClient) AuthSMSCode(code string) ([]byte, error) {
	if client.twfId == "" {
		return nil, errors.New("SMS Auth not required")
	}

	twfId, err := AuthSms(client.server, client.username, client.password, client.twfId, code)
	if err != nil {
		return nil, err
	}

	return client.LoginByTwfId(twfId)
}

func (client *EasyConnectClient) AuthTOTP(code string) ([]byte, error) {
	if client.twfId == "" {
		return nil, errors.New("TOTP Auth not required")
	}

	twfId, err := TOTPAuth(client.server, client.username, client.password, client.twfId, code)
	if err != nil {
		return nil, err
	}

	return client.LoginByTwfId(twfId)
}

func (client *EasyConnectClient) LoginByTwfId(twfId string) ([]byte, error) {
	if len(twfId) != 16 {
		return nil, errors.New("无效的 VPN 会话标识")
	}
	agentToken, err := ECAgentToken(client.server, twfId)
	if err != nil {
		return nil, err
	}

	// Parse Server config
	if ParseServConfig {
		parser.ParseResourceLists(client.server, twfId, DebugDump, &client.rules)
		parser.ParseConfLists(client.server, twfId, DebugDump)
	}

	client.token = (*[48]byte)([]byte(agentToken + twfId))

	// Query IP (keep the connection used so it's not closed too early, otherwise i/o stream will be closed)
	client.clientIp, client.queryConn, err = QueryIp(client.server, client.token)
	if err != nil {
		return nil, err
	}

	return client.clientIp, nil
}

func (client *EasyConnectClient) ServeSocks5(socksBind string, debugDump bool) error {
	if client.queryConn == nil || len(client.clientIp) != 4 {
		return errors.New("未分配 VPN 地址")
	}
	defer client.queryConn.Close()
	listener, err := net.Listen("tcp", socksBind)
	if err != nil {
		return fmt.Errorf("SOCKS5 监听失败，请检查端口是否被占用: %w", err)
	}
	client.endpoint = &EasyConnectEndpoint{outbound: make(chan []byte, 128)}
	client.ipStack = SetupStack(client.clientIp, client.endpoint)
	defer client.ipStack.Destroy()
	ip := client.clientIp
	ipRev := [4]byte{ip[3], ip[2], ip[1], ip[0]}
	return serveTunnel(listener, client.socksServer(), func(ctx context.Context) error {
		return runProtocol(ctx, client.endpoint, client.server, client.token, &ipRev, debugDump)
	})
}
