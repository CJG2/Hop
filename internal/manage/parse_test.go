package manage

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseSSH(t *testing.T) {
	for in, want := range map[string]HostSpec{
		"ssh -i ~/.ssh/id_rsa_prod -p 2222 ec2-user@10.200.0.197": {HostName: "10.200.0.197", User: "ec2-user", Port: "2222", IdentityFile: "~/.ssh/id_rsa_prod"},
		"ssh 10.0.0.5":                     {HostName: "10.0.0.5"},
		"ssh -l admin -p2200 box.example":  {HostName: "box.example", User: "admin", Port: "2200"},
		"ssh -o Port=2022 -o User=root h":  {HostName: "h", User: "root", Port: "2022"},
		"ssh -J bastion -t admin@10.1.1.1": {HostName: "10.1.1.1", User: "admin"},
		"ssh ssh://deploy@srv:2201":        {HostName: "srv", User: "deploy", Port: "2201"},
		"admin@10.1.1.1":                   {HostName: "10.1.1.1", User: "admin"},
	} {
		got, _ := ParseSSH(in)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("ParseSSH(%q) = %+v, attendu %+v", in, got, want)
		}
	}
	if _, n := ParseSSH("ssh -i k -p 1 u@h"); n != 4 {
		t.Errorf("4 champs attendus, eu %d", n)
	}
}

func TestParseRange(t *testing.T) {
	for in, want := range map[string]string{
		"10.200.2.10-13":      "10.200.2.10 10.200.2.11 10.200.2.12 10.200.2.13",
		"10.0.0.5, 10.0.0.9":  "10.0.0.5 10.0.0.9",
		"10.0.0.5 10.0.0.7-8": "10.0.0.5 10.0.0.7 10.0.0.8",
		"":                    "",
	} {
		got, err := ParseRange(in)
		if err != nil || strings.Join(got, " ") != want {
			t.Errorf("ParseRange(%q) = %v, %v", in, got, err)
		}
	}
	for _, bad := range []string{"10.0.0.9-5", "10.0.0.1-300", "abc", "10.0.0", "10.0.0.1-", "999.0.0.1", "10.0.0.0-100,10.0.1.0-100"} {
		if _, err := ParseRange(bad); err == nil {
			t.Errorf("ParseRange(%q) devrait échouer", bad)
		}
	}
}

func TestHelpers(t *testing.T) {
	if NextIP("10.200.0.196") != "10.200.0.197" || NextIP("10.0.0.254") != "" || NextIP("host") != "" {
		t.Error("NextIP")
	}
	if got := SplitTags("prod, #web api,,"); !reflect.DeepEqual(got, []string{"prod", "web", "api"}) {
		t.Errorf("SplitTags = %v", got)
	}
	if got := mergeTags([]string{"prod", "web"}, []string{"prod"}, []string{"production", "WEB"}); !reflect.DeepEqual(got, []string{"web", "production"}) {
		t.Errorf("mergeTags = %v", got)
	}
}
