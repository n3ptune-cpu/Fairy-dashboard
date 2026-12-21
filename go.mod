module github.com/n3ptune-cpu/Fairy-dashboard

go 1.27.4

require (
	github.com/coreos/go-oidc/v3 v3.21.0
	github.com/n3ptune-cpu/Fairy-agent v0.11.1-0.20261221194159-fe11832e9faa
	golang.org/x/oauth2 v0.37.0
	golang.org/x/sys v0.49.0
	gopkg.in/yaml.v3 v3.0.1
)

require github.com/go-jose/go-jose/v4 v4.1.9 // indirect

godebug multipathtcp=0
