package aws

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	elbv2 "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	"github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2/types"
	corev1 "k8s.io/api/core/v1"
)

func (p *elbProvider) reconcileSubnets(ctx context.Context, elb *types.LoadBalancer, desired []string) error {
	current := make([]string, 0, len(elb.AvailabilityZones))
	for _, az := range elb.AvailabilityZones {
		if az.SubnetId != nil {
			current = append(current, *az.SubnetId)
		}
	}
	if subnetSetEqual(current, desired) {
		return nil
	}
	_, err := p.elb.SetSubnets(ctx, &elbv2.SetSubnetsInput{
		LoadBalancerArn: elb.LoadBalancerArn,
		Subnets:         desired,
	})
	return err
}

func subnetSetEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	as := make(map[string]struct{}, len(a))
	for _, s := range a {
		as[s] = struct{}{}
	}
	for _, s := range b {
		if _, ok := as[s]; !ok {
			return false
		}
	}
	return true
}

func (p *elbProvider) reconcileLoadBalancerAttributes(ctx context.Context, lbARN string, svc *corev1.Service) error {
	attrs := parseLBAttributes(svc.Annotations[annotationLBAttributes])
	if len(attrs) == 0 {
		return nil
	}
	_, err := p.elb.ModifyLoadBalancerAttributes(ctx, &elbv2.ModifyLoadBalancerAttributesInput{
		LoadBalancerArn: aws.String(lbARN),
		Attributes:      attrs,
	})
	return err
}

func parseLBAttributes(v string) []types.LoadBalancerAttribute {
	var attrs []types.LoadBalancerAttribute
	for _, kv := range splitCSV(v) {
		k, val, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		attrs = append(attrs, types.LoadBalancerAttribute{
			Key:   aws.String(strings.TrimSpace(k)),
			Value: aws.String(strings.TrimSpace(val)),
		})
	}
	return attrs
}

// parseTags parses the additional-resource-tags annotation (comma-separated
// key=value pairs) into ELBv2 tags. The controller-owned owner tag cannot be
// overridden, and duplicate or empty keys are dropped.
func parseTags(v string) []types.Tag {
	var tags []types.Tag
	seen := make(map[string]struct{})
	for _, kv := range splitCSV(v) {
		k, val, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		if key == "" || key == tagOwnerKey {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		tags = append(tags, types.Tag{
			Key:   aws.String(key),
			Value: aws.String(strings.TrimSpace(val)),
		})
	}
	return tags
}

// reconcileTags makes the load balancer's user-managed tags match the
// additional-resource-tags annotation: it adds or updates tags listed there and
// removes any other tag, except the controller-owned owner tag, which is left
// untouched.
func (p *elbProvider) reconcileTags(ctx context.Context, lbARN string, svc *corev1.Service) error {
	desired := make(map[string]string)
	for _, t := range parseTags(svc.Annotations[annotationAdditionalTags]) {
		desired[aws.ToString(t.Key)] = aws.ToString(t.Value)
	}

	tagDescriptions, err := p.describeTags(ctx, []string{lbARN})
	if err != nil {
		return err
	}
	current := make(map[string]string)
	for _, td := range tagDescriptions {
		for _, t := range td.Tags {
			current[aws.ToString(t.Key)] = aws.ToString(t.Value)
		}
	}

	var toSet []types.Tag
	for k, v := range desired {
		if cur, ok := current[k]; !ok || cur != v {
			toSet = append(toSet, types.Tag{Key: aws.String(k), Value: aws.String(v)})
		}
	}

	var toRemove []string
	for k := range current {
		if k == tagOwnerKey {
			continue
		}
		if _, ok := desired[k]; !ok {
			toRemove = append(toRemove, k)
		}
	}

	if len(toRemove) > 0 {
		if _, err := p.elb.RemoveTags(ctx, &elbv2.RemoveTagsInput{
			ResourceArns: []string{lbARN},
			TagKeys:      toRemove,
		}); err != nil {
			return err
		}
	}
	if len(toSet) > 0 {
		if _, err := p.elb.AddTags(ctx, &elbv2.AddTagsInput{
			ResourceArns: []string{lbARN},
			Tags:         toSet,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (p *elbProvider) reconcileTargetGroupHealthCheck(ctx context.Context, tgARN string, svc *corev1.Service) error {
	input := &elbv2.ModifyTargetGroupInput{TargetGroupArn: aws.String(tgARN)}
	var changed bool

	if v := svc.Annotations[annotationHealthCheckProtocol]; v != "" {
		input.HealthCheckProtocol = types.ProtocolEnum(v)
		changed = true
	}
	if v := svc.Annotations[annotationHealthCheckPort]; v != "" {
		input.HealthCheckPort = aws.String(v)
		changed = true
	}
	if v := svc.Annotations[annotationHealthCheckPath]; v != "" {
		input.HealthCheckPath = aws.String(v)
		changed = true
	}
	if v, err := healthCheckInt32(svc, annotationHealthCheckIntervalSeconds); err != nil {
		return err
	} else if v != nil {
		input.HealthCheckIntervalSeconds = v
		changed = true
	}
	if v, err := healthCheckInt32(svc, annotationHealthCheckTimeoutSeconds); err != nil {
		return err
	} else if v != nil {
		input.HealthCheckTimeoutSeconds = v
		changed = true
	}
	if v, err := healthCheckInt32(svc, annotationHealthyThresholdCount); err != nil {
		return err
	} else if v != nil {
		input.HealthyThresholdCount = v
		changed = true
	}
	if v, err := healthCheckInt32(svc, annotationUnhealthyThresholdCount); err != nil {
		return err
	} else if v != nil {
		input.UnhealthyThresholdCount = v
		changed = true
	}

	if !changed {
		return nil
	}
	_, err := p.elb.ModifyTargetGroup(ctx, input)
	return err
}

func healthCheckInt32(svc *corev1.Service, annotation string) (*int32, error) {
	v := svc.Annotations[annotation]
	if v == "" {
		return nil, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return nil, fmt.Errorf("invalid %s: %w", annotation, err)
	}
	return aws.Int32(int32(n)), nil
}
