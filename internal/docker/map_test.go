package docker

import (
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/image"
)

func TestMapContainerAndCompose(t *testing.T) {
	item := mapContainer(container.Summary{
		ID:     "abc",
		Names:  []string{"/web"},
		Image:  "nginx",
		State:  "running",
		Status: "Up 2 minutes",
		Labels: map[string]string{composeLabel: "demo"},
		Ports:  []container.PortSummary{{PrivatePort: 80, PublicPort: 8080}},
	})
	if item.Name != "web" || item.Project != "demo" || item.Ports != "8080:80" {
		t.Fatalf("mapped = %+v", item)
	}
	grouped := groupCompose([]ContainerItem{item, {ID: "2", Project: "demo", State: "exited"}})
	if len(grouped) != 1 || grouped[0].Total != 2 || grouped[0].Running != 1 {
		t.Fatalf("compose = %+v", grouped)
	}
}

func TestMapImage(t *testing.T) {
	item := mapImage(image.Summary{ID: "sha256:1234567890abcdef", RepoTags: []string{"nginx:latest"}, Size: 10, Containers: 2})
	if item.Name != "nginx:latest" || item.UsedBy != 2 {
		t.Fatalf("image = %+v", item)
	}
}
