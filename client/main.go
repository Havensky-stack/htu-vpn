package main

import (
	"errors"
	"flag"
	"log"
	"os"

	"EasierConnect/core"
	"EasierConnect/listener"
)

func main() {
	// CLI args
	host, port, username, password, twfId := "", 0, "", "", ""
	flag.StringVar(&host, "server", "", "EasyConnect server address (e.g. vpn.nju.edu.cn, sslvpn.sysu.edu.cn)")
	flag.StringVar(&username, "username", "", "Your username")
	flag.StringVar(&password, "password", "", "Your password")
	flag.StringVar(&core.SocksBind, "socks-bind", "127.0.0.1:1080", "The addr socks5 server listens on (e.g. 0.0.0.0:1080)")
	flag.StringVar(&twfId, "twf-id", "", "Login using twfID captured (mostly for debug usage)")
	flag.IntVar(&port, "port", 443, "EasyConnect port address (e.g. 443)")
	core.DebugDump = false
	core.ParseServConfig = true
	flag.BoolVar(&core.DebugDump, "debug-dump", false, "Log packet sizes and routing details for debugging")
	flag.BoolVar(&core.ParseServConfig, "parse", true, "parse server config")
	useVault := flag.Bool("keychain", false, "Remember HTU credentials in the macOS login Keychain")
	forget := flag.Bool("forget-credentials", false, "Remove saved HTU credentials from the macOS Keychain and exit")
	flag.Parse()
	var onLogin func()
	if *forget || *useVault {
		store := systemVault()
		if store == nil {
			log.Fatal("此版本不支持 macOS 钥匙串。设置 HTU_NO_KEYCHAIN=1 可手动登录。")
		}
		if *forget {
			if err := store.forget(); err != nil {
				log.Fatalf("清除 VPN 凭据失败: %v", err)
			}
			log.Print("已清除本机保存的 HTU VPN 凭据。")
			return
		}
		if !keychainAllowed(host, port, core.SocksBind) || username != "" || password != "" || twfId != "" || os.Getenv("EC_USER") != "" || os.Getenv("EC_PASS") != "" {
			log.Fatal("钥匙串仅用于河师大 VPN 和本机回环端口，请勿同时传入其他凭据。")
		}
		creds, save, err := prepareCredentials(store, promptLogin)
		if err != nil {
			log.Fatal(err)
		}
		username, password, onLogin = creds.Username, creds.Password, save
	}

	// 本地补丁：支持用环境变量传凭据，避免出现在进程参数里
	if username == "" {
		username = os.Getenv("EC_USER")
	}
	if password == "" {
		password = os.Getenv("EC_PASS")
	}

	if host == "" || ((username == "" || password == "") && twfId == "") {
		log.Printf("Starting as ECAgent mode. For more infomations: `EasierConnect --help`.\n")
		listener.StartECAgent()
	} else {
		if err := core.RunClient(host, port, username, password, twfId, onLogin); err != nil {
			if *useVault && errors.Is(err, core.ErrInvalidCredentials) {
				log.Print("如已改密或需要切换账号，请运行 htu-forget.command 后重新启动。")
			}
			log.Fatal(err)
		}
	}
}
