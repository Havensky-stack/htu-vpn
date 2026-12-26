package parser

import (
	"bytes"
	"encoding/xml"
	"io"
	"log"
	"net/http"

	"EasierConnect/core/gateway"
)

func ParseXml(in any, host string, path string, twfid string) (string, bool) {
	c := gateway.HTTPClient()
	defer c.CloseIdleConnections()
	addr := "https://" + host + path
	req, err := http.NewRequest("GET", addr, nil)
	if err != nil {
		return "", false
	}
	req.Header.Set("Cookie", "TWFID="+twfid)
	req.Header.Set("Content-Type", "text/html; charset=utf-8")

	resp, err := c.Do(req)
	if err != nil {
		log.Print(err)
		log.Printf("Cannot request %s \n", path)
		return "", false
	}

	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", false
	}
	var buf bytes.Buffer
	if _, err = io.Copy(&buf, resp.Body); err != nil {
		return "", false
	}
	err = xml.Unmarshal(buf.Bytes(), &in)
	if err != nil {
		log.Print(err)
		log.Printf("Cannot parse %s \n", path)

		return buf.String(), false
	} else {
		log.Printf("Parsed %s \n", path)

		return buf.String(), true
	}

}
