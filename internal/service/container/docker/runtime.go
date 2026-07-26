package docker

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/docker/go-units"
	dockercontainer "github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"

	"container-mgmt/internal/domain"
)

// Runtime implements domain.ContainerRuntime against the Docker Engine API.
type Runtime struct {
	cli *client.Client
}

func NewRuntime(host string) (*Runtime, error) {
	opts := []client.Opt{client.FromEnv, client.WithAPIVersionNegotiation()}
	if host != "" {
		opts = append(opts, client.WithHost(host))
	}
	cli, err := client.NewClientWithOpts(opts...)
	if err != nil {
		return nil, fmt.Errorf("create docker client: %w", err)
	}
	return &Runtime{cli: cli}, nil
}

func (r *Runtime) Create(ctx context.Context, spec domain.ContainerSpec) (string, error) {
	hostConfig := &dockercontainer.HostConfig{
		Mounts: []mount.Mount{
			{
				Type:   mount.TypeBind,
				Source: spec.VolumePath,
				Target: spec.MountPath,
			},
		},
	}

	if spec.CPULimit != "" {
		if cores, err := parseCPULimit(spec.CPULimit); err == nil {
			hostConfig.Resources.NanoCPUs = int64(cores * 1e9)
		}
	}
	if spec.MemoryLimit != "" {
		if bytesLimit, err := units.RAMInBytes(spec.MemoryLimit); err == nil {
			hostConfig.Resources.Memory = bytesLimit
		}
	}

	resp, err := r.cli.ContainerCreate(ctx, client.ContainerCreateOptions{
		Image:      spec.Image,
		HostConfig: hostConfig,
		Name:       spec.Name,
	})
	if err != nil {
		return "", fmt.Errorf("docker container create: %w", err)
	}
	return resp.ID, nil
}

func (r *Runtime) Start(ctx context.Context, externalRef string) error {
	if _, err := r.cli.ContainerStart(ctx, externalRef, client.ContainerStartOptions{}); err != nil {
		return fmt.Errorf("docker container start: %w", err)
	}
	return nil
}

func (r *Runtime) Stop(ctx context.Context, externalRef string) error {
	if _, err := r.cli.ContainerStop(ctx, externalRef, client.ContainerStopOptions{}); err != nil {
		return fmt.Errorf("docker container stop: %w", err)
	}
	return nil
}

func (r *Runtime) Remove(ctx context.Context, externalRef string) error {
	if _, err := r.cli.ContainerRemove(ctx, externalRef, client.ContainerRemoveOptions{Force: true}); err != nil {
		return fmt.Errorf("docker container remove: %w", err)
	}
	return nil
}

func (r *Runtime) Inspect(ctx context.Context, externalRef string) (domain.ContainerStatus, error) {
	info, err := r.cli.ContainerInspect(ctx, externalRef, client.ContainerInspectOptions{})
	if err != nil {
		return "", fmt.Errorf("docker container inspect: %w", err)
	}
	return mapStatus(info.Container.State.Status), nil
}

func (r *Runtime) Logs(ctx context.Context, externalRef string) (string, error) {
	rc, err := r.cli.ContainerLogs(ctx, externalRef, client.ContainerLogsOptions{ShowStdout: true, ShowStderr: true, Tail: "200"})
	if err != nil {
		return "", fmt.Errorf("docker container logs: %w", err)
	}
	defer rc.Close()

	var buf bytes.Buffer
	if _, err := io.Copy(&buf, rc); err != nil {
		return "", fmt.Errorf("read docker logs: %w", err)
	}
	return buf.String(), nil
}

func mapStatus(dockerStatus dockercontainer.ContainerState) domain.ContainerStatus {
	switch dockerStatus {
	case dockercontainer.StateRunning:
		return domain.ContainerStatusRunning
	case dockercontainer.StateCreated, dockercontainer.StateExited, dockercontainer.StatePaused, dockercontainer.StateDead:
		return domain.ContainerStatusStopped
	default:
		return domain.ContainerStatusError
	}
}

func parseCPULimit(s string) (float64, error) {
	var cores float64
	_, err := fmt.Sscanf(s, "%f", &cores)
	return cores, err
}
