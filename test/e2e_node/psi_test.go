/*
Copyright 2024 The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package e2enode

import (
	"context"
	"time"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/uuid"
	kubeletconfig "k8s.io/kubernetes/pkg/kubelet/apis/config"
	"k8s.io/kubernetes/test/e2e/feature"
	"k8s.io/kubernetes/test/e2e/framework"
	e2epod "k8s.io/kubernetes/test/e2e/framework/pod"
	admissionapi "k8s.io/pod-security-admission/api"
	"k8s.io/utils/ptr"

	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
)

var _ = SIGDescribe("PSINodeCondition", framework.WithSerial(), framework.WithSlow(), framework.WithDisruptive(), feature.PSINodeCondition, func() {
	f := framework.NewDefaultFramework("psi-node-condition-test")
	f.NamespacePodSecurityLevel = admissionapi.LevelPrivileged

	ginkgo.Context("when we run containers that should cause SystemMemoryContentionPressure", func() {
		tempSetCurrentKubeletConfig(f, func(ctx context.Context, initialConfig *kubeletconfig.KubeletConfiguration) {
			if initialConfig.FeatureGates == nil {
				initialConfig.FeatureGates = make(map[string]bool)
			}
			initialConfig.FeatureGates["PSINodeCondition"] = true

			// Set a very low threshold so it triggers easily
			initialConfig.SystemMemoryContentionThreshold = ptr.To[float64](0.0001) // 0.01%
		})

		ginkgo.It("should eventually set SystemMemoryContentionPressure to True", func(ctx context.Context) {
			podName := "memory-hog-pod-" + string(uuid.NewUUID())
			pod := getMemhogPod(podName, "memory-hog", v1.ResourceRequirements{})
			e2ePodClient := e2epod.NewPodClient(f)
			_ = e2ePodClient.Create(ctx, pod)

			ginkgo.By("Waiting for the condition to be true")
			gomega.Eventually(ctx, func(ctx context.Context) bool {
				node := getLocalNode(ctx, f)
				return hasNodeConditionTrue(node, v1.NodeSystemMemoryContentionPressure)
			}, 3*time.Minute, 5*time.Second).Should(gomega.BeTrue(), "Node should eventually have SystemMemoryContentionPressure condition")

			ginkgo.By("Deleting the pod")
			_ = e2ePodClient.Delete(ctx, pod.Name, *metav1.NewDeleteOptions(0))

			ginkgo.By("Waiting for the condition to be false")
			// PSI metrics evaluate over 10s and 60s windows, so wait long enough for averages to drop off
			gomega.Eventually(ctx, func(ctx context.Context) bool {
				node := getLocalNode(ctx, f)
				return !hasNodeConditionTrue(node, v1.NodeSystemMemoryContentionPressure)
			}, 5*time.Minute, 5*time.Second).Should(gomega.BeTrue(), "Node should eventually NOT have SystemMemoryContentionPressure condition")
		})
	})
})

func hasNodeConditionTrue(node *v1.Node, conditionType v1.NodeConditionType) bool {
	for _, condition := range node.Status.Conditions {
		if condition.Type == conditionType && condition.Status == v1.ConditionTrue {
			return true
		}
	}
	return false
}
