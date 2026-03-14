variable "kubeconfig_path" {
  description = "Path to the kubeconfig file"
  type        = string
  default     = "~/.kube/config"
}

variable "kube_context" {
  description = "Kubeconfig context to use (leave empty for current context)"
  type        = string
  default     = ""
}

variable "target_manifest" {
  description = "Apply only a specific manifest file (e.g. '05-secrets.yaml'). Leave empty to apply all."
  type        = string
  default     = ""
}

variable "provider_name" {
  description = "Kubernetes provider used to provision the cluster (aws, gcp, azure, minikube, kind, local)"
  type        = string
  default     = "minikube"
}

variable "cluster_name" {
  description = "Name of the Kubernetes cluster"
  type        = string
  default     = "kubeshadow-lab"
}

variable "region" {
  description = "Cloud region for cluster deployment"
  type        = string
  default     = ""
}

variable "cluster_size" {
  description = "Cluster size: minimal, small, or medium"
  type        = string
  default     = "minimal"

  validation {
    condition     = contains(["minimal", "small", "medium"], var.cluster_size)
    error_message = "cluster_size must be one of: minimal, small, medium"
  }
}

variable "use_spot" {
  description = "Use spot/preemptible instances for cost savings (cloud providers only)"
  type        = bool
  default     = false
}
