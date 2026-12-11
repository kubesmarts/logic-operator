package controller

import (
	"context"
	"regexp"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var imageDigestPattern = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)

// containerImage returns the image of the named container in the pod spec, or "" when absent.
func containerImage(spec *corev1.PodSpec, name string) string {
	for i := range spec.Containers {
		if spec.Containers[i].Name == name {
			return spec.Containers[i].Image
		}
	}
	return ""
}

// parseImageDigest extracts "sha256:<64 hex>" from a containerStatuses[].imageID, whose prefix
// varies by runtime (docker-pullable://repo@sha256:..., repo@sha256:..., sha256:...).
// It returns "" when no valid digest is found.
func parseImageDigest(imageID string) string {
	digest := imageID
	if i := strings.LastIndex(digest, "@"); i >= 0 {
		digest = digest[i+1:]
	} else if i := strings.Index(digest, "://"); i >= 0 {
		digest = digest[i+len("://"):]
	}
	if !imageDigestPattern.MatchString(digest) {
		return ""
	}
	return digest
}

// agreedImageDigest returns the digest reported for the named container by the pods running image,
// or "" when no pod reports a parsable digest or the pods disagree. Pods running another image
// (e.g. during a rollout) and terminating pods are ignored. With requireReady only pods whose
// container is ready are considered.
func agreedImageDigest(pods []corev1.Pod, container, image string, requireReady bool) string {
	agreed := ""
	for i := range pods {
		pod := &pods[i]
		if pod.DeletionTimestamp != nil || containerImage(&pod.Spec, container) != image {
			continue
		}
		for _, cs := range pod.Status.ContainerStatuses {
			if cs.Name != container || (requireReady && !cs.Ready) {
				continue
			}
			digest := parseImageDigest(cs.ImageID)
			if digest == "" {
				continue
			}
			if agreed != "" && agreed != digest {
				return ""
			}
			agreed = digest
		}
	}
	return agreed
}

// resolveImageStatus returns the image and digest to record. The previous digest is kept while
// nothing new is observed, and dropped when the image changed since it was recorded.
func resolveImageStatus(prevImage, prevDigest, image, observedDigest string) (string, string) {
	if observedDigest != "" {
		return image, observedDigest
	}
	if image != prevImage {
		return image, ""
	}
	return image, prevDigest
}

// observeWorkloadImage reads the image of the named container from the workload pod spec and the
// digest from the pods matching selector, merging them with the previously recorded values.
func observeWorkloadImage(ctx context.Context, c client.Reader, namespace string, podSpec *corev1.PodSpec, container string,
	selector map[string]string, prevImage, prevDigest string, requireReady bool) (string, string, error) {
	image := containerImage(podSpec, container)

	var pods corev1.PodList
	if err := c.List(ctx, &pods, client.InNamespace(namespace), client.MatchingLabels(selector)); err != nil {
		return "", "", err
	}
	image, digest := resolveImageStatus(prevImage, prevDigest, image, agreedImageDigest(pods.Items, container, image, requireReady))
	return image, digest, nil
}
