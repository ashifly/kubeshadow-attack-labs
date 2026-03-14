output "deployed_manifests" {
  description = "List of manifest files that were deployed"
  value       = keys(kubernetes_manifest.lab)
}
