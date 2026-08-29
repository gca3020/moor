// Command compose-sdk-prototype is throwaway integration code. It is not the
// production Moor adapter.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	composecli "github.com/compose-spec/compose-go/v2/cli"
	"github.com/compose-spec/compose-go/v2/types"
	command "github.com/docker/cli/cli/command"
	cliflags "github.com/docker/cli/cli/flags"
	"github.com/docker/compose/v5/pkg/api"
	compose "github.com/docker/compose/v5/pkg/compose"
	client "github.com/moby/moby/client"
)

const (
	repositoryLabel = "io.moor.repository"
	mooringLabel    = "io.moor.mooring"
	repositoryID    = "prototype-repository"
	mooringID       = "sdk-probe"
	projectName     = "moor-sdk-probe"
)

func main() {
	var host string
	var fixture string
	var buildxPluginDir string
	flag.StringVar(&host, "docker-host", "", "explicit Docker Engine URL (required for lifecycle)")
	flag.StringVar(&fixture, "fixture", "./internal/composeadapter/prototype/fixtures/lifecycle", "fixture directory")
	flag.StringVar(&buildxPluginDir, "buildx-plugin-dir", "", "explicit directory containing docker-buildx")
	flag.Parse()
	if flag.NArg() != 1 {
		fatalf("usage: go run ./internal/composeadapter/prototype [flags] environment|lifecycle|observation|pull-build|changes|external")
	}
	switch flag.Arg(0) {
	case "environment":
		runEnvironmentProbe(fixture)
	case "lifecycle":
		if host == "" {
			fatalf("--docker-host is required; ambient Docker endpoint discovery is intentionally disabled")
		}
		runLifecycle(host, buildxPluginDir, fixture)
	case "observation":
		if host == "" {
			fatalf("--docker-host is required; ambient Docker endpoint discovery is intentionally disabled")
		}
		runObservation(host, buildxPluginDir, fixture)
	case "pull-build":
		if host == "" {
			fatalf("--docker-host is required; ambient Docker endpoint discovery is intentionally disabled")
		}
		runPullBuild(host, buildxPluginDir, fixture)
	case "changes":
		if host == "" {
			fatalf("--docker-host is required; ambient Docker endpoint discovery is intentionally disabled")
		}
		runChanges(host, buildxPluginDir, fixture)
	case "external":
		if host == "" {
			fatalf("--docker-host is required; ambient Docker endpoint discovery is intentionally disabled")
		}
		runExternal(host, buildxPluginDir, fixture)
	default:
		fatalf("unknown scenario %q", flag.Arg(0))
	}
}

func runExternal(host, buildxPluginDir, fixture string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	sdk, dockerClient, _ := newSDK(ctx, host, buildxPluginDir)
	defer dockerClient.Close()
	network, err := dockerClient.NetworkCreate(ctx, "moor-sdk-external-network", client.NetworkCreateOptions{
		Labels: map[string]string{"owner": "operator"},
	})
	must(err)
	defer dockerClient.NetworkRemove(context.Background(), network.ID, client.NetworkRemoveOptions{})
	volume, err := dockerClient.VolumeCreate(ctx, client.VolumeCreateOptions{
		Name:   "moor-sdk-external-volume",
		Labels: map[string]string{"owner": "operator"},
	})
	must(err)
	defer dockerClient.VolumeRemove(context.Background(), volume.Volume.Name, client.VolumeRemoveOptions{Force: true})

	project := loadProject(absolute(fixture), nil)
	addOwnership(project)
	must(sdk.Up(ctx, project, api.UpOptions{
		Create: api.CreateOptions{Recreate: api.RecreateForce},
		Start:  api.StartOptions{Wait: true, WaitTimeout: time.Minute},
	}))
	must(sdk.Down(ctx, project.Name, api.DownOptions{Project: project, Volumes: true}))
	networks, err := dockerClient.NetworkList(ctx, client.NetworkListOptions{
		Filters: make(client.Filters).Add("name", "moor-sdk-external-network"),
	})
	must(err)
	volumes, err := dockerClient.VolumeList(ctx, client.VolumeListOptions{
		Filters: make(client.Filters).Add("name", "moor-sdk-external-volume"),
	})
	must(err)
	fmt.Printf("destroy preserved-external-network=%t preserved-external-volume=%t\n", len(networks.Items) == 1, len(volumes.Items) == 1)
}

func runChanges(host, buildxPluginDir, fixture string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	dir := copyFixture(fixture)
	sdk, dockerClient, _ := newSDK(ctx, host, buildxPluginDir)
	defer dockerClient.Close()
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()
		_ = sdk.Down(cleanupCtx, projectName, api.DownOptions{Volumes: true})
	}()

	up := func(recreate string) (*types.Project, string) {
		project := loadProject(dir, nil)
		addOwnership(project)
		must(sdk.Up(ctx, project, api.UpOptions{
			Create: api.CreateOptions{Recreate: recreate},
			Start:  api.StartOptions{Wait: true, WaitTimeout: time.Minute},
		}))
		containers, err := sdk.Ps(ctx, project.Name, api.PsOptions{Project: project, All: true})
		must(err)
		return project, containers[0].ID
	}

	project, baseID := up(api.RecreateForce)
	service := project.Services["probe"]
	fmt.Printf("inputs compose=%s env=%s config=%s bind=%s\n",
		project.ComposeFiles[0], service.EnvFiles[0].Path,
		project.Configs["probe-config"].File, service.Volumes[0].Source)

	must(os.WriteFile(filepath.Join(dir, "unrelated.txt"), []byte("changed unrelated\n"), 0o600))
	_, unrelatedID := up(api.RecreateDiverged)
	must(os.WriteFile(filepath.Join(dir, "bind.txt"), []byte("changed bind\n"), 0o600))
	_, bindNormalID := up(api.RecreateDiverged)
	_, bindForcedID := up(api.RecreateForce)
	must(os.WriteFile(filepath.Join(dir, "service.env"), []byte("FILE_VALUE=changed\n"), 0o600))
	_, envID := up(api.RecreateDiverged)
	must(os.WriteFile(filepath.Join(dir, "config.txt"), []byte("changed config\n"), 0o600))
	_, configID := up(api.RecreateDiverged)
	composePath := filepath.Join(dir, "compose.yaml")
	composeData, err := os.ReadFile(composePath)
	must(err)
	composeData = bytes.Replace(composeData, []byte("sleep infinity"), []byte("sleep 999999"), 1)
	must(os.WriteFile(composePath, composeData, 0o600))
	_, composeID := up(api.RecreateDiverged)

	fmt.Printf("changes unrelated-recreated=%t bind-normal-recreated=%t bind-forced-recreated=%t env-recreated=%t config-recreated=%t compose-recreated=%t\n",
		baseID != unrelatedID,
		unrelatedID != bindNormalID,
		bindNormalID != bindForcedID,
		bindForcedID != envID,
		envID != configID,
		configID != composeID,
	)
}

func copyFixture(source string) string {
	destination, err := os.MkdirTemp("", "moor-compose-sdk-fixture-")
	must(err)
	must(os.CopyFS(destination, os.DirFS(absolute(source))))
	return destination
}

func runPullBuild(host, buildxPluginDir, fixture string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	dir := copyFixture(fixture)
	project := loadProject(dir, nil)
	addOwnership(project)
	sdk, dockerClient, output := newSDK(ctx, host, buildxPluginDir)
	defer dockerClient.Close()
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()
		_ = sdk.Down(cleanupCtx, project.Name, api.DownOptions{Project: project, Volumes: true})
	}()

	_, pullBefore := dockerClient.ImageInspect(ctx, "busybox:1.37.0-glibc")
	_, buildBefore := dockerClient.ImageInspect(ctx, "moor-sdk-build-probe:prototype")
	up := func(recreate string) (*types.Project, []api.ContainerSummary) {
		project := loadProject(dir, nil)
		addOwnership(project)
		must(sdk.Up(ctx, project, api.UpOptions{
			Create: api.CreateOptions{
				Build:    &api.BuildOptions{Progress: "plain"},
				Recreate: recreate,
			},
			Start: api.StartOptions{Wait: true, WaitTimeout: time.Minute},
		}))
		containers, err := sdk.Ps(ctx, project.Name, api.PsOptions{Project: project, All: true})
		must(err)
		return project, containers
	}
	project, containers := up(api.RecreateForce)
	builtID := containerIDForService(containers, "built")
	_, pullAfter := dockerClient.ImageInspect(ctx, "busybox:1.37.0-glibc")
	_, buildAfter := dockerClient.ImageInspect(ctx, "moor-sdk-build-probe:prototype")
	fmt.Printf("pull missing-before=%t present-after=%t\n", pullBefore != nil, pullAfter == nil)
	fmt.Printf("build missing-before=%t present-after=%t\n", buildBefore != nil, buildAfter == nil)
	must(os.WriteFile(filepath.Join(dir, "unrelated.txt"), []byte("unrelated change\n"), 0o600))
	_, containers = up(api.RecreateDiverged)
	unrelatedID := containerIDForService(containers, "built")
	must(os.WriteFile(filepath.Join(dir, "build", "build-input.txt"), []byte("changed build input\n"), 0o600))
	_, containers = up(api.RecreateDiverged)
	changedID := containerIDForService(containers, "built")
	fmt.Printf("build-context unrelated-recreated=%t input-recreated=%t\n", builtID != unrelatedID, unrelatedID != changedID)
	if output.Len() != 0 {
		fmt.Printf("compose output:\n%s", output.String())
	}
}

func containerIDForService(containers []api.ContainerSummary, service string) string {
	for _, container := range containers {
		if container.Service == service {
			return container.ID
		}
	}
	fatalf("service %q has no container", service)
	return ""
}

func runObservation(host, buildxPluginDir, fixture string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	project := loadProject(absolute(fixture), nil)
	addOwnership(project)
	sdk, dockerClient, _ := newSDK(ctx, host, buildxPluginDir)
	defer dockerClient.Close()
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()
		_ = sdk.Down(cleanupCtx, project.Name, api.DownOptions{Project: project, Volumes: true})
	}()
	must(sdk.Up(ctx, project, api.UpOptions{Create: api.CreateOptions{Recreate: api.RecreateForce}}))
	time.Sleep(4 * time.Second)
	containers, err := sdk.Ps(ctx, project.Name, api.PsOptions{Project: project, All: true})
	must(err)
	for _, container := range containers {
		fmt.Printf("service=%s state=%s health=%s exit=%d\n", container.Service, container.State, container.Health, container.ExitCode)
	}
}

func runEnvironmentProbe(fixture string) {
	dir := absolute(fixture)
	project := loadProject(dir, []string{"MOOR_EXPLICIT_PROBE=from-explicit-input"})
	service := project.Services["probe"]
	for _, key := range []string{"EXPLICIT", "AMBIENT"} {
		value := service.Environment[key]
		if value == nil {
			fmt.Printf("%s=<missing>\n", key)
		} else {
			fmt.Printf("%s=%s\n", key, *value)
		}
	}
}

func runLifecycle(host, buildxPluginDir, fixture string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	dir := absolute(fixture)
	project := loadProject(dir, []string{"PROBE_MESSAGE=explicit-value"})
	addOwnership(project)
	sdk, dockerClient, output := newSDK(ctx, host, buildxPluginDir)
	defer dockerClient.Close()
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()
		if err := sdk.Down(cleanupCtx, project.Name, api.DownOptions{Project: project, Volumes: true}); err != nil {
			fmt.Fprintf(os.Stderr, "cleanup: %v\n", err)
		}
	}()

	up := func(recreate string) []api.ContainerSummary {
		must(sdk.Up(ctx, project, api.UpOptions{
			Create: api.CreateOptions{Recreate: recreate},
			Start:  api.StartOptions{Wait: true, WaitTimeout: time.Minute},
		}))
		containers, err := sdk.Ps(ctx, project.Name, api.PsOptions{Project: project, All: true})
		must(err)
		return containers
	}
	containers := up(api.RecreateDiverged)
	for _, container := range containers {
		fmt.Printf("container name=%s state=%s health=%s repository=%s mooring=%s\n",
			container.Name, container.State, container.Health,
			container.Labels[repositoryLabel], container.Labels[mooringLabel])
	}

	filter := make(client.Filters).Add("label", repositoryLabel+"="+repositoryID, mooringLabel+"="+mooringID)
	networks, err := dockerClient.NetworkList(ctx, client.NetworkListOptions{Filters: filter})
	must(err)
	for _, network := range networks.Items {
		fmt.Printf("network name=%s repository=%s mooring=%s\n", network.Name, network.Labels[repositoryLabel], network.Labels[mooringLabel])
	}
	volumes, err := dockerClient.VolumeList(ctx, client.VolumeListOptions{Filters: filter})
	must(err)
	for _, volume := range volumes.Items {
		fmt.Printf("volume name=%s repository=%s mooring=%s\n", volume.Name, volume.Labels[repositoryLabel], volume.Labels[mooringLabel])
	}

	originalID := containers[0].ID
	convergedID := up(api.RecreateDiverged)[0].ID
	forcedID := up(api.RecreateForce)[0].ID
	fmt.Printf("recreation unchanged=%t forced=%t\n", originalID == convergedID, convergedID != forcedID)

	must(sdk.Down(ctx, project.Name, api.DownOptions{Project: project, Volumes: false}))
	volumes, err = dockerClient.VolumeList(ctx, client.VolumeListOptions{Filters: filter})
	must(err)
	fmt.Printf("down preserved-volume=%t\n", len(volumes.Items) == 1)
	up(api.RecreateDiverged)
	must(sdk.Down(ctx, project.Name, api.DownOptions{Project: project, Volumes: true}))
	volumes, err = dockerClient.VolumeList(ctx, client.VolumeListOptions{Filters: filter})
	must(err)
	fmt.Printf("destroy removed-volume=%t\n", len(volumes.Items) == 0)

	collision, err := dockerClient.NetworkCreate(ctx, project.Name+"_collision", client.NetworkCreateOptions{
		Labels: map[string]string{api.ProjectLabel: project.Name},
	})
	must(err)
	defer dockerClient.NetworkRemove(context.Background(), collision.ID, client.NetworkRemoveOptions{})
	err = checkOwnership(ctx, dockerClient, project.Name)
	fmt.Printf("collision rejected=%t detail=%q\n", err != nil, err)
	_, _ = dockerClient.NetworkRemove(ctx, collision.ID, client.NetworkRemoveOptions{})
	expectedCollision, err := dockerClient.NetworkCreate(ctx, project.Name+"_probe", client.NetworkCreateOptions{})
	must(err)
	defer dockerClient.NetworkRemove(context.Background(), expectedCollision.ID, client.NetworkRemoveOptions{})
	err = requireNamedNetworkOwnership(ctx, dockerClient, project.Name+"_probe")
	fmt.Printf("unlabelled-name-collision rejected=%t detail=%q\n", err != nil, err)
	if output.Len() != 0 {
		fmt.Printf("compose output:\n%s", output.String())
	}
}

func requireNamedNetworkOwnership(ctx context.Context, dockerClient *client.Client, expectedName string) error {
	networks, err := dockerClient.NetworkList(ctx, client.NetworkListOptions{
		Filters: make(client.Filters).Add("name", expectedName),
	})
	if err != nil {
		return err
	}
	for _, network := range networks.Items {
		if network.Name == expectedName {
			return requireOwnership("network", network.Name, network.Labels)
		}
	}
	return nil
}

func checkOwnership(ctx context.Context, dockerClient *client.Client, project string) error {
	projectFilter := make(client.Filters).Add("label", api.ProjectLabel+"="+project)
	containers, err := dockerClient.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: projectFilter})
	if err != nil {
		return err
	}
	for _, container := range containers.Items {
		if err := requireOwnership("container", container.ID, container.Labels); err != nil {
			return err
		}
	}
	networks, err := dockerClient.NetworkList(ctx, client.NetworkListOptions{Filters: projectFilter})
	if err != nil {
		return err
	}
	for _, network := range networks.Items {
		if err := requireOwnership("network", network.Name, network.Labels); err != nil {
			return err
		}
	}
	volumes, err := dockerClient.VolumeList(ctx, client.VolumeListOptions{Filters: projectFilter})
	if err != nil {
		return err
	}
	for _, volume := range volumes.Items {
		if err := requireOwnership("volume", volume.Name, volume.Labels); err != nil {
			return err
		}
	}
	return nil
}

func requireOwnership(kind, name string, labels map[string]string) error {
	if labels[repositoryLabel] != repositoryID || labels[mooringLabel] != mooringID {
		return fmt.Errorf("%s %q has Compose project identity without exact Moor ownership", kind, name)
	}
	return nil
}

// loadProject deliberately uses compose-go rather than api.Compose.LoadProject:
// Compose v5.5.0 unconditionally imports os.Environ in the latter.
func loadProject(dir string, environment []string) *types.Project {
	configPath := filepath.Join(dir, "compose.yaml")
	projectOptions := []composecli.ProjectOptionsFn{
		composecli.WithWorkingDirectory(dir),
		composecli.WithName(projectName),
		composecli.WithEnv(environment),
	}
	if _, err := os.Stat(filepath.Join(dir, ".env")); err == nil {
		projectOptions = append(projectOptions,
			composecli.WithEnvFiles(filepath.Join(dir, ".env")),
			composecli.WithDotEnv,
		)
	} else if !os.IsNotExist(err) {
		must(err)
	}
	opts, err := composecli.NewProjectOptions([]string{configPath}, projectOptions...)
	must(err)
	project, err := opts.LoadProject(context.Background())
	must(err)
	return project
}

func addOwnership(project *types.Project) {
	moor := types.Labels{repositoryLabel: repositoryID, mooringLabel: mooringID}
	for name, service := range project.Services {
		service.CustomLabels = types.Labels{
			api.ProjectLabel:     project.Name,
			api.ServiceLabel:     name,
			api.VersionLabel:     api.ComposeVersion,
			api.WorkingDirLabel:  project.WorkingDir,
			api.ConfigFilesLabel: strings.Join(project.ComposeFiles, ","),
			api.OneoffLabel:      "False",
		}
		for key, value := range moor {
			service.CustomLabels[key] = value
		}
		project.Services[name] = service
	}
	for name, network := range project.Networks {
		network.CustomLabels = cloneLabels(moor)
		project.Networks[name] = network
	}
	for name, volume := range project.Volumes {
		volume.CustomLabels = cloneLabels(moor)
		project.Volumes[name] = volume
	}
}

func cloneLabels(labels types.Labels) types.Labels {
	result := make(types.Labels, len(labels))
	for key, value := range labels {
		result[key] = value
	}
	return result
}

func newSDK(ctx context.Context, host, buildxPluginDir string) (api.Compose, *client.Client, *bytes.Buffer) {
	dockerClient, err := client.New(client.WithHost(host), client.WithAPIVersionNegotiation())
	must(err)
	configDir, err := os.MkdirTemp("", "moor-compose-sdk-config-")
	must(err)
	if buildxPluginDir != "" {
		config, err := json.Marshal(map[string][]string{"cliPluginsExtraDirs": {buildxPluginDir}})
		must(err)
		must(os.WriteFile(filepath.Join(configDir, "config.json"), config, 0o600))
	}
	output := &bytes.Buffer{}
	dockerCLI, err := command.NewDockerCli(
		command.WithBaseContext(ctx),
		command.WithAPIClient(dockerClient),
		command.WithCombinedStreams(output),
		command.WithInputStream(io.NopCloser(bytes.NewReader(nil))),
	)
	must(err)
	must(dockerCLI.Initialize(&cliflags.ClientOptions{ConfigDir: configDir, Hosts: []string{host}}, command.WithAPIClient(dockerClient)))
	sdk, err := compose.NewComposeService(dockerCLI,
		compose.WithStreams(output, output, bytes.NewReader(nil)),
		compose.WithPrompt(compose.AlwaysOkPrompt()),
		compose.WithProxyConfig(map[string]string{}),
	)
	must(err)
	return sdk, dockerClient, output
}

func absolute(path string) string {
	result, err := filepath.Abs(path)
	must(err)
	return result
}

func must(err error) {
	if err != nil {
		fatalf("%v", err)
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
