package connector

import (
	"fmt"
	"net/url"
)

type Target struct {
	Scheme   string
	User     string
	Password string
	Host     string
	Port     string
	Encoding string
}

func Parse(raw string) (*Target, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}

	t := &Target{
		Scheme: u.Scheme,
		Host:   u.Hostname(),
		Port:   u.Port(),
	}

	// --- ユーザー名とパスワード ---
	if u.User != nil {
		t.User = u.User.Username()
		pass, ok := u.User.Password()
		if ok {
			t.Password = pass
		}

		fmt.Println("User:", t.User)
		fmt.Println("Pass:", t.Password)

	}

	// --- エンコーディング（?enc=sjis など） ---
	q := u.Query()
	if enc := q.Get("enc"); enc != "" {
		t.Encoding = enc
	}

	// --- デフォルトポート ---
	if t.Port == "" {
		switch t.Scheme {
		case "ssh":
			t.Port = "22"
		case "telnet":
			t.Port = "23"
		}
	}

	return t, nil
}
