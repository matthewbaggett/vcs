package forge

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	urlRe = regexp.MustCompile(`^(https?|ssh)://(?:[^@/]+@)?([^/:]+)(:[0-9]+)?/(.+)$`)
	scpRe = regexp.MustCompile(`^[^@/]+@([^:]+):(.+)$`)
)

// defaultPorts are the ports that a web address does not need to name.
var defaultPorts = map[string]string{"http": ":80", "https": ":443"}

// ParseRemote returns the host and the owner/name path of a git remote URL. The host keeps the
// port of a web address, because the API answers there. It drops the port of an SSH address.
func ParseRemote(url string) (host, repo string, err error) {
	url = strings.TrimSpace(url)
	var m []string
	if u := urlRe.FindStringSubmatch(url); u != nil {
		h := u[2]
		if u[1] != "ssh" && u[3] != defaultPorts[u[1]] {
			h += u[3]
		}
		m = []string{u[0], h, u[4]}
	} else {
		m = scpRe.FindStringSubmatch(url)
	}
	if m == nil {
		return "", "", fmt.Errorf("cannot read the remote %q", url)
	}
	repo = strings.TrimSuffix(strings.Trim(m[2], "/"), ".git")
	if strings.Count(repo, "/") != 1 {
		return "", "", fmt.Errorf("the remote %q is not owner/name", url)
	}
	return m[1], repo, nil
}
