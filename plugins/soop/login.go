package soop

import (
	"encoding/json"
	"fmt"
	"horsaen/afreeca-downloader/tools"
	"io"
	"net/http"
	"strings"
	"time"
)

type LoginStruct struct {
	Result int `json:"RESULT"`
}

func UserLogin(username, password string) bool {
	url := "https://login.sooplive.co.kr/app/LoginAction.php"

	payload := fmt.Sprintf("szWork=login&szType=json&szUid=%s&szPassword=%s&isSaveId=false&szScriptVar=oLoginRet&szAction=&isLoginRetain=Y", username, password)

	resp, err := tools.DoWithRetry(httpClient, func() (*http.Request, error) {
		req, err := http.NewRequest("POST", url, strings.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Add("content-type", "application/x-www-form-urlencoded")
		return req, nil
	}, 3, time.Second)

	if err != nil || resp == nil {
		return false
	}

	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	var login LoginStruct
	json.Unmarshal(body, &login)

	fmt.Print(login.Result)

	if login.Result == 1 {
		cookies := resp.Cookies()

		for _, cookie := range cookies {
			if cookie.Name == "AuthTicket" {
				tools.WriteCookies(cookie.Value, "soop")
				return true
			}
		}
	}

	return false
}
