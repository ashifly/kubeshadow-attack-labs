package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// ClusterConfig represents cluster configuration options
type ClusterConfig struct {
	NumNodes    int
	MinNodes    int
	MaxNodes    int
	MachineType string
	DiskSize    string
	DiskType    string
}

// DeployLab provisions a Kubernetes cluster and deploys all lab manifests via Terraform.
// provider: aws | gcp | azure | minikube | kind | local
// region: cloud region (empty = use provider default)
// clusterName: name for the cluster
// clusterSize: minimal | small | medium
// useSpot: use spot/preemptible instances
// targetManifest: if non-empty, deploy only this YAML file
func DeployLab(provider, region, clusterName, clusterSize string, useSpot bool, targetManifest string) error {
	fmt.Println("🎯 KubeShadow Attack Labs — Deployment")
	fmt.Println("=======================================")

	// Set provider-specific default regions
	if region == "" {
		switch provider {
		case "aws":
			region = "us-west-2"
		case "gcp":
			region = "us-west2"
		case "azure":
			region = "eastus"
		}
	}
	if provider == "gcp" {
		region = normalizeGCPRegion(region)
	}

	// Step 1: Provision cluster
	validProviders := []string{"aws", "gcp", "azure", "minikube", "kind", "local"}
	if !contains(validProviders, provider) {
		return fmt.Errorf("invalid provider: %s. Valid: %s", provider, strings.Join(validProviders, ", "))
	}

	if contains([]string{"aws", "gcp", "azure"}, provider) {
		fmt.Printf("🔐 Authenticate with %s first:\n", strings.ToUpper(provider))
		if err := authenticateCloudProvider(provider); err != nil {
			return fmt.Errorf("authentication failed: %w", err)
		}
		fmt.Printf("☁️  Provisioning %s cluster: %s (%s)\n", provider, clusterName, clusterSize)
		if err := provisionCloudCluster(provider, region, clusterName, clusterSize, useSpot); err != nil {
			return err
		}
	} else {
		fmt.Printf("🏠 Setting up local cluster: %s (%s)\n", provider, clusterName)
		if err := provisionLocalCluster(provider, clusterName); err != nil {
			return err
		}
	}

	// Step 2: Deploy manifests via Terraform
	return runTerraformApply(targetManifest)
}

// DestroyLab tears down the Terraform-managed lab resources and optionally deletes the cluster.
func DestroyLab(provider, region, clusterName string) error {
	fmt.Println("🧹 KubeShadow Attack Labs — Teardown")
	fmt.Println("=====================================")

	// Step 1: Terraform destroy
	if err := runTerraformDestroy(); err != nil {
		fmt.Printf("⚠️  Warning: terraform destroy encountered issues: %v\n", err)
	}

	// Step 2: Delete cluster
	if contains([]string{"aws", "gcp", "azure", "minikube", "kind"}, provider) {
		if region == "" {
			switch provider {
			case "aws":
				region = "us-west-2"
			case "gcp":
				region = "us-west2"
			case "azure":
				region = "eastus"
			}
		}
		fmt.Printf("🗑️  Removing %s cluster: %s\n", provider, clusterName)
		if err := destroyCluster(provider, region, clusterName); err != nil {
			return fmt.Errorf("failed to destroy cluster: %w", err)
		}
	}

	fmt.Println("✅ Lab teardown complete!")
	return nil
}

// runTerraformApply runs terraform init + apply from the repo root.
func runTerraformApply(targetManifest string) error {
	repoRoot := getRepoRoot()
	fmt.Println("📦 Initialising Terraform...")

	initCmd := exec.Command("terraform", "init", "-input=false")
	initCmd.Dir = repoRoot
	initCmd.Stdout = os.Stdout
	initCmd.Stderr = os.Stderr
	if err := initCmd.Run(); err != nil {
		return fmt.Errorf("terraform init failed: %w", err)
	}

	args := []string{"apply", "-auto-approve"}
	if targetManifest != "" {
		args = append(args, "-var", fmt.Sprintf("target_manifest=%s", targetManifest))
		fmt.Printf("🎯 Deploying single manifest: %s\n", targetManifest)
	} else {
		fmt.Println("🚀 Deploying all lab manifests...")
	}

	applyCmd := exec.Command("terraform", args...)
	applyCmd.Dir = repoRoot
	applyCmd.Stdout = os.Stdout
	applyCmd.Stderr = os.Stderr
	if err := applyCmd.Run(); err != nil {
		return fmt.Errorf("terraform apply failed: %w", err)
	}

	fmt.Println("\n🎉 Lab deployment complete!")
	fmt.Println("Next steps:")
	fmt.Println("  1. Run recon:   kubeshadow recon")
	fmt.Println("  2. Exploit:     kubeshadow exploitation")
	return nil
}

// runTerraformDestroy runs terraform destroy from the repo root.
func runTerraformDestroy() error {
	repoRoot := getRepoRoot()
	fmt.Println("💥 Running terraform destroy...")

	cmd := exec.Command("terraform", "destroy", "-auto-approve")
	cmd.Dir = repoRoot
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// getRepoRoot returns the directory containing this lab.go file.
func getRepoRoot() string {
	// When compiled, use executable directory; fallback to cwd
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	_ = exe
	// Use working dir — user should run from repo root
	cwd, _ := os.Getwd()
	return cwd
}

// ─── Cloud cluster provisioning ───────────────────────────────────────────────

func provisionCloudCluster(provider, region, clusterName, clusterSize string, useSpot bool) error {
	switch provider {
	case "aws":
		return deployAWSCluster(region, clusterName, clusterSize, useSpot)
	case "gcp":
		return deployGCPCluster(region, clusterName, clusterSize, useSpot)
	case "azure":
		return deployAzureCluster(region, clusterName, clusterSize, useSpot)
	}
	return fmt.Errorf("unsupported cloud provider: %s", provider)
}

func deployAWSCluster(region, clusterName, clusterSize string, useSpot bool) error {
	fmt.Println("📦 Creating EKS cluster...")
	config := getAWSClusterConfig(clusterSize, useSpot)
	fmt.Printf("📊 Nodes: %d | Instance: %s | Disk: %s\n", config.NumNodes, config.MachineType, config.DiskSize)

	args := []string{
		"create", "cluster",
		"--name", clusterName,
		"--region", region,
		"--nodegroup-name", "workers",
		"--node-type", config.MachineType,
		"--nodes", fmt.Sprintf("%d", config.NumNodes),
		"--nodes-min", fmt.Sprintf("%d", config.MinNodes),
		"--nodes-max", fmt.Sprintf("%d", config.MaxNodes),
		"--managed", "--with-oidc", "--ssh-access",
		"--ssh-public-key", "kubeshadow-lab",
		"--full-ecr-access",
		"--node-volume-size", config.DiskSize,
		"--node-volume-type", config.DiskType,
		"--node-ami-family", "AmazonLinux2",
	}
	if useSpot {
		args = append(args, "--spot")
	}

	cmd := exec.Command("eksctl", args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("eksctl create cluster failed: %w", err)
	}

	cmd = exec.Command("aws", "eks", "update-kubeconfig", "--region", region, "--name", clusterName)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func deployGCPCluster(region, clusterName, clusterSize string, useSpot bool) error {
	fmt.Println("📦 Creating GKE cluster...")
	config := getGCPClusterConfig(clusterSize, useSpot)
	zone := region + "-b"

	args := []string{
		"container", "clusters", "create", clusterName,
		"--zone", zone,
		"--num-nodes", fmt.Sprintf("%d", config.NumNodes),
		"--machine-type", config.MachineType,
		"--disk-size", config.DiskSize,
		"--disk-type", config.DiskType,
		"--no-enable-insecure-kubelet-readonly-port",
	}
	if useSpot {
		args = append(args, "--preemptible")
	}

	cmd := exec.Command("gcloud", args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("gcloud create cluster failed: %w", err)
	}

	if err := ensureGKEAuthPlugin(); err != nil {
		return err
	}

	cmd = exec.Command("gcloud", "container", "clusters", "get-credentials", clusterName, "--zone", zone)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func deployAzureCluster(region, clusterName, clusterSize string, useSpot bool) error {
	fmt.Println("📦 Creating AKS cluster...")
	config := getAzureClusterConfig(clusterSize, useSpot)
	resourceGroup := clusterName + "-rg"

	cmd := exec.Command("az", "group", "create", "--name", resourceGroup, "--location", region)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to create resource group: %w", err)
	}

	args := []string{
		"aks", "create",
		"--resource-group", resourceGroup,
		"--name", clusterName,
		"--node-count", fmt.Sprintf("%d", config.NumNodes),
		"--node-vm-size", config.MachineType,
		"--node-osdisk-size", config.DiskSize,
		"--node-osdisk-type", config.DiskType,
		"--enable-addons", "monitoring",
		"--generate-ssh-keys",
		"--network-plugin", "kubenet",
	}
	if useSpot {
		args = append(args, "--enable-ultra-ssd")
	}

	cmd = exec.Command("az", args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("az aks create failed: %w", err)
	}

	cmd = exec.Command("az", "aks", "get-credentials", "--resource-group", resourceGroup, "--name", clusterName)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

// ─── Local cluster provisioning ───────────────────────────────────────────────

func provisionLocalCluster(provider, clusterName string) error {
	switch provider {
	case "minikube":
		return deployMinikube()
	case "kind":
		return deployKind(clusterName)
	case "local":
		cmd := exec.Command("kubectl", "cluster-info")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	}
	return fmt.Errorf("unsupported local provider: %s", provider)
}

func deployMinikube() error {
	fmt.Println("📦 Starting minikube...")
	cmd := exec.Command("minikube", "start", "--driver=docker", "--memory=4096", "--cpus=2")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("minikube start failed: %w", err)
	}
	for _, addon := range []string{"ingress", "metrics-server", "dashboard"} {
		exec.Command("minikube", "addons", "enable", addon).Run()
	}
	return nil
}

func deployKind(clusterName string) error {
	fmt.Println("📦 Creating kind cluster...")
	kindConfig := fmt.Sprintf(`kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
name: %s
nodes:
- role: control-plane
  kubeadmConfigPatches:
  - |
    kind: InitConfiguration
    nodeRegistration:
      kubeletExtraArgs:
        node-labels: "ingress-ready=true"
  extraPortMappings:
  - containerPort: 80
    hostPort: 80
    protocol: TCP
  - containerPort: 443
    hostPort: 443
    protocol: TCP
- role: worker
- role: worker`, clusterName)

	configFile := "kind-config.yaml"
	if err := os.WriteFile(configFile, []byte(kindConfig), 0644); err != nil {
		return fmt.Errorf("failed to write kind config: %w", err)
	}
	defer os.Remove(configFile)

	cmd := exec.Command("kind", "create", "cluster", "--config", configFile)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

// ─── Cluster destruction ───────────────────────────────────────────────────────

func destroyCluster(provider, region, clusterName string) error {
	switch provider {
	case "aws":
		cmd := exec.Command("eksctl", "delete", "cluster", "--name", clusterName, "--region", region, "--wait")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	case "gcp":
		region = normalizeGCPRegion(region)
		zone := region + "-b"
		cmd := exec.Command("gcloud", "container", "clusters", "delete", clusterName, "--zone", zone, "--quiet")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	case "azure":
		resourceGroup := clusterName + "-rg"
		cmd := exec.Command("az", "aks", "delete", "--resource-group", resourceGroup, "--name", clusterName, "--yes")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
		cmd = exec.Command("az", "group", "delete", "--name", resourceGroup, "--yes", "--no-wait")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		cmd.Run()
		return nil
	case "minikube":
		cmd := exec.Command("minikube", "stop")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	case "kind":
		cmd := exec.Command("kind", "delete", "cluster", "--name", clusterName)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	}
	return fmt.Errorf("unsupported provider: %s", provider)
}

// ─── Cloud auth ───────────────────────────────────────────────────────────────

func authenticateCloudProvider(provider string) error {
	isHeadless := os.Getenv("SSH_CONNECTION") != "" || os.Getenv("DISPLAY") == ""
	switch provider {
	case "aws":
		fmt.Println("   Run: aws configure  (or set AWS_ACCESS_KEY_ID / AWS_SECRET_ACCESS_KEY env vars)")
	case "gcp":
		if isHeadless {
			fmt.Println("   Run: gcloud auth login --no-launch-browser")
		} else {
			fmt.Println("   Run: gcloud auth login && gcloud auth application-default login")
		}
	case "azure":
		if isHeadless {
			fmt.Println("   Run: az login --use-device-code")
		} else {
			fmt.Println("   Run: az login")
		}
	}
	fmt.Print("   Press Enter when authenticated...")
	bufio.NewReader(os.Stdin).ReadString('\n')
	return nil
}

// ─── Cluster config helpers ───────────────────────────────────────────────────

func getBaseClusterConfig(clusterSize string) ClusterConfig {
	switch clusterSize {
	case "small":
		return ClusterConfig{NumNodes: 2, MinNodes: 1, MaxNodes: 3, MachineType: "t3.small", DiskSize: "50", DiskType: "gp2"}
	case "medium":
		return ClusterConfig{NumNodes: 3, MinNodes: 2, MaxNodes: 5, MachineType: "t3.medium", DiskSize: "100", DiskType: "gp2"}
	default: // minimal
		return ClusterConfig{NumNodes: 1, MinNodes: 1, MaxNodes: 2, MachineType: "t3.micro", DiskSize: "30", DiskType: "gp2"}
	}
}

func getAWSClusterConfig(clusterSize string, _ bool) ClusterConfig {
	c := getBaseClusterConfig(clusterSize)
	c.DiskType = "gp3"
	if clusterSize == "minimal" {
		c.MachineType = "t3.small"
	} else if clusterSize == "small" {
		c.MachineType = "t3.medium"
	} else {
		c.MachineType = "t3.large"
	}
	return c
}

func getGCPClusterConfig(clusterSize string, useSpot bool) ClusterConfig {
	c := getBaseClusterConfig(clusterSize)
	c.DiskType = "pd-standard"
	switch clusterSize {
	case "medium":
		c.MachineType = "e2-standard-4"
	default:
		c.MachineType = "e2-standard-2"
	}
	return c
}

func getAzureClusterConfig(clusterSize string, useSpot bool) ClusterConfig {
	c := getBaseClusterConfig(clusterSize)
	c.DiskType = "StandardSSD_LRS"
	if clusterSize == "medium" {
		c.MachineType = "Standard_B4ms"
	} else {
		c.MachineType = "Standard_B2s"
	}
	return c
}

// ─── GCP helpers ──────────────────────────────────────────────────────────────

func normalizeGCPRegion(region string) string {
	if strings.Contains(region, "-") {
		parts := strings.Split(region, "-")
		if len(parts) >= 3 {
			return strings.Join(parts[:len(parts)-1], "-") + parts[len(parts)-1]
		}
	}
	return region
}

func ensureGKEAuthPlugin() error {
	if exec.Command("gke-gcloud-auth-plugin", "--version").Run() == nil {
		return nil
	}
	fmt.Println("   Installing gke-gcloud-auth-plugin...")
	cmd := exec.Command("gcloud", "components", "install", "gke-gcloud-auth-plugin", "--quiet")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err == nil {
		if exec.Command("gke-gcloud-auth-plugin", "--version").Run() == nil {
			return nil
		}
	}
	if runtime.GOOS == "linux" {
		cmd = exec.Command("sudo", "apt-get", "install", "-y", "google-cloud-sdk-gke-gcloud-auth-plugin")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err == nil {
			return nil
		}
	}
	return fmt.Errorf("could not install gke-gcloud-auth-plugin — install manually and retry")
}

// ─── Utilities ────────────────────────────────────────────────────────────────

func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}
