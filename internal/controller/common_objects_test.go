package controller

import (
	"testing"

	"github.com/onsi/gomega"

	logicv1 "github.com/kubesmarts/logic-operator/api/v1"
)

func TestChildLabels(t *testing.T) {
	g := gomega.NewWithT(t)

	t.Run("propagates CR labels with operator labels", func(t *testing.T) {
		g = gomega.NewWithT(t)
		rt := &logicv1.LogicFlowRuntime{}
		rt.Name = testRuntimeName
		rt.Labels = map[string]string{testLabelTeam: testPlatformLabel}

		labels := ChildLabels(rt)
		g.Expect(labels).To(gomega.HaveKeyWithValue(testLabelKeyName, testRuntimeName))
		g.Expect(labels).To(gomega.HaveKeyWithValue(testLabelKeyManagedBy, LabelManagedBy))
		g.Expect(labels).To(gomega.HaveKeyWithValue(testLabelTeam, testPlatformLabel))
		g.Expect(labels).NotTo(gomega.HaveKey(LabelKeyComponent))
		g.Expect(labels).NotTo(gomega.HaveKey(LabelKeyVersion))
		g.Expect(labels).NotTo(gomega.HaveKey(LabelKeyOperatorVersion))
	})

	t.Run("owner labels cannot impersonate operator-owned labels", func(t *testing.T) {
		g = gomega.NewWithT(t)
		rt := &logicv1.LogicFlowRuntime{}
		rt.Name = testRuntimeName
		rt.Labels = map[string]string{
			LabelKeyOperatorVersion: "user",
			LabelKeyComponent:       "user",
			LabelKeyVersion:         "user",
			LabelKeyPartOf:          "user-part-of",
		}

		for _, labels := range []map[string]string{ChildLabels(rt), ChildLabelsInstance(rt, "app")} {
			g.Expect(labels).NotTo(gomega.HaveKey(LabelKeyOperatorVersion))
			g.Expect(labels).NotTo(gomega.HaveKey(LabelKeyComponent))
			g.Expect(labels).NotTo(gomega.HaveKey(LabelKeyVersion))
			g.Expect(labels).To(gomega.HaveKeyWithValue(LabelKeyPartOf, "user-part-of"))
		}
	})

	t.Run("part-of is omitted when the owner has none", func(t *testing.T) {
		g = gomega.NewWithT(t)
		rt := &logicv1.LogicFlowRuntime{}
		rt.Name = testRuntimeName
		g.Expect(ChildLabels(rt)).NotTo(gomega.HaveKey(LabelKeyPartOf))
		g.Expect(ChildLabelsInstance(rt, "app")).NotTo(gomega.HaveKey(LabelKeyPartOf))
	})

	t.Run("operator labels override CR labels", func(t *testing.T) {
		g = gomega.NewWithT(t)
		rt := &logicv1.LogicFlowRuntime{}
		rt.Name = testRuntimeName
		rt.Labels = map[string]string{testLabelKeyManagedBy: "user-override"}

		labels := ChildLabels(rt)
		g.Expect(labels).To(gomega.HaveKeyWithValue(testLabelKeyManagedBy, LabelManagedBy))
	})
}

func TestSelectorLabels(t *testing.T) {
	g := gomega.NewWithT(t)
	sel := SelectorLabels(testRuntimeName)
	g.Expect(sel).To(gomega.HaveLen(1))
	g.Expect(sel).To(gomega.HaveKeyWithValue(testLabelKeyName, testRuntimeName))
}
