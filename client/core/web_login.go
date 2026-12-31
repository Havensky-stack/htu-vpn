package core

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	utls "github.com/refraction-networking/utls"

	"EasierConnect/core/gateway"
)

var ERR_NEXT_AUTH_SMS = errors.New("SMS Code required")
var ERR_NEXT_AUTH_TOTP = errors.New("current user's TOTP bound")

var ErrInvalidCredentials = errors.New("账号或 VPN 密码错误 (20004)")

func authField(body []byte, name string) string {
	value := regexp.MustCompile("<" + name + ">([^<]+)</" + name + ">").FindSubmatch(body)
	if len(value) != 2 {
		return ""
	}
	return string(value[1])
}

func loginFailure(body string) error {
	code := authField([]byte(body), "ErrorCode")
	if code == "20004" {
		return ErrInvalidCredentials
	}
	if n, err := strconv.Atoi(code); err == nil {
		return fmt.Errorf("VPN 登录失败 (错误码 %d)", n)
	}
	return errors.New("VPN 登录失败，网关没有返回有效的登录结果")
}

func WebLogin(server string, username string, password string) (string, error) {
	server = "https://" + server

	c := gateway.HTTPClient()
	defer c.CloseIdleConnections()

	addr := server + "/por/login_auth.csp?apiversion=1"
	log.Printf("Login Request: %s", addr)

	resp, err := c.Get(addr)
	if err != nil {
		return "", err
	}

	defer resp.Body.Close()

	var buf bytes.Buffer
	if _, err := io.Copy(&buf, resp.Body); err != nil {
		resp.Body.Close()
		return "", err
	}

	twfId := authField(buf.Bytes(), "TwfID")
	rsaKey := authField(buf.Bytes(), "RSA_ENCRYPT_KEY")
	if len(twfId) != 16 || rsaKey == "" {
		return "", errors.New("网关登录响应不完整，请检查网络")
	}
	rsaExpMatch := regexp.MustCompile(`<RSA_ENCRYPT_EXP>(.*)</RSA_ENCRYPT_EXP>`).FindSubmatch(buf.Bytes())
	rsaExp := ""
	if rsaExpMatch != nil {
		rsaExp = string(rsaExpMatch[1])
	} else {
		log.Printf("Warning: No RSA_ENCRYPT_EXP, using default.")
		rsaExp = "65537"
	}

	csrfMatch := regexp.MustCompile(`<CSRF_RAND_CODE>(.*)</CSRF_RAND_CODE>`).FindSubmatch(buf.Bytes())
	csrfCode := ""
	if csrfMatch != nil {
		csrfCode = string(csrfMatch[1])
		password += "_" + csrfCode
	} else {
		log.Printf("WARNING: No CSRF Code Match. Maybe you're connecting to an older server? Continue anyway...")
	}

	pubKey := rsa.PublicKey{}
	pubKey.E, _ = strconv.Atoi(rsaExp)
	moduls := big.Int{}
	if _, ok := moduls.SetString(rsaKey, 16); !ok {
		return "", errors.New("网关登录响应无效")
	}
	pubKey.N = &moduls

	encryptedPassword, err := rsa.EncryptPKCS1v15(rand.Reader, &pubKey, []byte(password))
	if err != nil {
		return "", err
	}
	encryptedPasswordHex := hex.EncodeToString(encryptedPassword)

	addr = server + "/por/login_psw.csp?anti_replay=1&encrypt=1&type=cs"
	log.Printf("Login Request: %s", addr)

	form := url.Values{
		"svpn_rand_code":    {""},
		"mitm":              {""},
		"svpn_req_randcode": {csrfCode},
		"svpn_name":         {username},
		"svpn_password":     {encryptedPasswordHex},
	}

	req, err := http.NewRequest("POST", addr, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Cookie", "TWFID="+twfId)

	resp, err = c.Do(req)
	if err != nil {
		return "", err
	}

	buf.Reset()
	if _, err := io.Copy(&buf, resp.Body); err != nil {
		resp.Body.Close()
		return "", err
	}
	defer resp.Body.Close()

	// SMS Code Process
	if strings.Contains(buf.String(), "<NextService>auth/sms</NextService>") || strings.Contains(buf.String(), "<NextAuth>2</NextAuth>") {
		log.Print("SMS code required.")

		addr = server + "/por/login_sms.csp?apiversion=1"
		log.Printf("SMS Request: %s", addr)
		req, err = http.NewRequest("POST", addr, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("Cookie", "TWFID="+twfId)

		resp, err = c.Do(req)
		if err != nil {
			return "", err
		}

		buf.Reset()
		if _, err := io.Copy(&buf, resp.Body); err != nil {
			resp.Body.Close()
			return "", err
		}
		defer resp.Body.Close()

		if !strings.Contains(buf.String(), "验证码已发送到您的手机") && !strings.Contains(buf.String(), "<USER_PHONE>") {
			return "", errors.New("无法获取短信验证码")
		}

		log.Printf("SMS Code is sent or still valid.")

		return twfId, ERR_NEXT_AUTH_SMS
	}

	// TOTP Authnication Process (Edited by JHong)
	if strings.Contains(buf.String(), "<NextService>auth/token</NextService>") || strings.Contains(buf.String(), "<NextServiceSubType>totp</NextServiceSubType>") {
		log.Print("TOTP Authnication required.")
		return twfId, ERR_NEXT_AUTH_TOTP
	}

	if strings.Contains(buf.String(), "<NextAuth>-1</NextAuth>") || !strings.Contains(buf.String(), "<NextAuth>") {
		log.Print("No NextAuth found.")
	} else {
		return "", errors.New("网关要求暂不支持的验证方式")
	}

	if !strings.Contains(buf.String(), "<Result>1</Result>") {
		return "", loginFailure(buf.String())
	}

	twfIdMatch := regexp.MustCompile(`<TwfID>(.*)</TwfID>`).FindSubmatch(buf.Bytes())
	if twfIdMatch != nil {
		twfId = string(twfIdMatch[1])
	}

	log.Printf("Web Login process done.")

	return twfId, nil
}

func AuthSms(server string, username string, password string, twfId string, smsCode string) (string, error) {
	c := gateway.HTTPClient()
	defer c.CloseIdleConnections()

	addr := "https://" + server + "/por/login_sms1.csp?apiversion=1"
	log.Printf("SMS Request: %s", addr)
	form := url.Values{
		"svpn_inputsms": {smsCode},
	}

	req, err := http.NewRequest("POST", addr, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Cookie", "TWFID="+twfId)

	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if _, err := io.Copy(&buf, resp.Body); err != nil {
		resp.Body.Close()
		return "", err
	}
	defer resp.Body.Close()

	if !strings.Contains(buf.String(), "Auth sms suc") {
		return "", errors.New("短信验证码验证失败")
	}

	twfId = authField(buf.Bytes(), "TwfID")
	if len(twfId) != 16 {
		return "", errors.New("网关未返回有效会话")
	}
	log.Print("SMS Code verification SUCCESS")

	return twfId, nil
}

// JHong Implementing.......
func TOTPAuth(server string, username string, password string, twfId string, TOTPCode string) (string, error) {
	c := gateway.HTTPClient()
	defer c.CloseIdleConnections()

	addr := "https://" + server + "/por/login_token.csp"
	log.Printf("TOTP token Request: %s", addr)
	form := url.Values{
		"svpn_inputtoken": {TOTPCode},
	}

	req, err := http.NewRequest("POST", addr, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Cookie", "TWFID="+twfId)

	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if _, err := io.Copy(&buf, resp.Body); err != nil {
		resp.Body.Close()
		return "", err
	}

	defer resp.Body.Close()

	if !strings.Contains(buf.String(), "suc") {
		return "", errors.New("动态验证码验证失败")
	}

	twfId = authField(buf.Bytes(), "TwfID")
	if len(twfId) != 16 {
		return "", errors.New("网关未返回有效会话")
	}
	log.Print("TOTP verification SUCCESS")

	return twfId, nil
}

func ECAgentToken(server string, twfId string) (string, error) {
	host, _, err := net.SplitHostPort(server)
	if err != nil {
		return "", err
	}
	dialConn, err := gateway.DialContext(context.Background(), "tcp", server)
	if err != nil {
		return "", err
	}
	defer dialConn.Close()
	if err = dialConn.SetDeadline(time.Now().Add(handshakeTimeout)); err != nil {
		return "", err
	}
	conn := utls.UClient(dialConn, &utls.Config{ServerName: host}, utls.HelloGolang)
	defer conn.Close()

	// When you establish a HTTPS connection to server and send a valid request with TWFID to it
	// The **TLS ServerHello SessionId** is the first part of token
	log.Printf("ECAgent Request: /por/conf.csp & /por/rclist.csp")
	_, err = io.WriteString(conn, "GET /por/conf.csp HTTP/1.1\r\nHost: "+server+"\r\nCookie: TWFID="+twfId+"\r\n\r\nGET /por/rclist.csp HTTP/1.1\r\nHost: "+server+"\r\nCookie: TWFID="+twfId+"\r\n\r\n")
	if err != nil {
		return "", err
	}

	if _, err = io.ReadFull(conn, make([]byte, 8)); err != nil {
		return "", err
	}
	hello := conn.HandshakeState.ServerHello
	if hello == nil || len(hello.SessionId) < 16 {
		return "", errors.New("网关没有返回有效的会话标识")
	}
	return hex.EncodeToString(hello.SessionId)[:31] + "\x00", nil
}
