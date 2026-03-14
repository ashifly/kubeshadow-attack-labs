terraform {
  required_providers {
    kubernetes = {
      source  = "hashicorp/kubernetes"
      version = "~> 2.27"
    }
  }
  required_version = ">= 1.5.0"
}

provider "kubernetes" {
  config_path    = var.kubeconfig_path
  config_context = var.kube_context
}

locals {
  # If target_manifest is set, deploy only that file; otherwise deploy all YAMLs
  manifest_files = var.target_manifest != "" ? toset([var.target_manifest]) : toset([
    for f in fileset("${path.module}/manifests", "*.yaml") : f
  ])
}

resource "kubernetes_manifest" "lab" {
  for_each = local.manifest_files

  manifest = yamldecode(file("${path.module}/manifests/${each.value}"))
}
