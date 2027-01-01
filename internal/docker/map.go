package docker

import (
	"fmt"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/api/types/network"
)

func mapContainer(item container.Summary) ContainerItem {
	project := ""
	if item.Labels != nil {
		project = item.Labels[composeLabel]
	}
	return ContainerItem{
		ID:      item.ID,
		Name:    containerName(item.Names),
		Image:   item.Image,
		State:   string(item.State),
		Status:  item.Status,
		Ports:   formatPorts(item.Ports),
		Project: project,
	}
}

func mapImage(item image.Summary) ImageItem {
	name := item.ID
	if len(item.RepoTags) > 0 && item.RepoTags[0] != "<none>:<none>" {
		name = item.RepoTags[0]
	}
	id := item.ID
	if strings.HasPrefix(id, "sha256:") && len(id) > 19 {
		id = id[:19]
	}
	return ImageItem{ID: item.ID, Name: name, Size: item.Size, Created: item.Created, UsedBy: item.Containers}
}

func mapNetwork(item network.Summary) NetworkItem {
	subnet := ""
	if len(item.IPAM.Config) > 0 && item.IPAM.Config[0].Subnet.IsValid() {
		subnet = item.IPAM.Config[0].Subnet.String()
	}
	return NetworkItem{ID: item.ID, Name: item.Name, Driver: item.Driver, Scope: item.Scope, Subnet: subnet}
}

func containerName(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return strings.TrimPrefix(names[0], "/")
}

func formatPorts(ports []container.PortSummary) string {
	parts := make([]string, 0, len(ports))
	for _, port := range ports {
		if port.PublicPort > 0 {
			parts = append(parts, fmt.Sprintf("%d:%d", port.PublicPort, port.PrivatePort))
			continue
		}
		parts = append(parts, fmt.Sprintf("%d", port.PrivatePort))
	}
	return strings.Join(parts, ", ")
}
