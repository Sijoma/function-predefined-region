package main

import (
	"context"
	"fmt"

	"github.com/crossplane/crossplane-runtime/v2/pkg/fieldpath"
	"github.com/crossplane/function-sdk-go/errors"
	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/request"
	"github.com/crossplane/function-sdk-go/response"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/sijoma/function-predefined-region/input/v1beta1"
)

// Function returns whatever response you ask it to.
type Function struct {
	fnv1.UnimplementedFunctionRunnerServiceServer

	log logging.Logger
}

// RunFunction runs the Function.
func (f *Function) RunFunction(_ context.Context, req *fnv1.RunFunctionRequest) (*fnv1.RunFunctionResponse, error) {
	f.log.Info("Running function", "tag", req.GetMeta().GetTag())

	rsp := response.To(req, response.DefaultTTL)

	in := &v1beta1.Input{}
	if err := request.GetInput(req, in); err != nil {
		// You can set a custom status condition on the claim. This allows you to
		// communicate with the user. See the link below for status condition
		// guidance.
		// https://github.com/kubernetes/community/blob/master/contributors/devel/sig-architecture/api-conventions.md#typical-status-properties
		response.ConditionFalse(rsp, "FunctionSuccess", "InternalError").
			WithMessage("Something went wrong.").
			TargetCompositeAndClaim()

		// You can emit an event regarding the claim. This allows you to communicate
		// with the user. Note that events should be used sparingly and are subject
		// to throttling; see the issue below for more information.
		// https://github.com/crossplane/crossplane/issues/5802
		response.Warning(rsp, errors.New("something went wrong")).
			TargetCompositeAndClaim()

		response.Fatal(rsp, errors.Wrapf(err, "cannot get Function input from %T", req))
		return rsp, nil
	}

	oxr, err := request.GetObservedCompositeResource(req)
	if err != nil {
		response.Fatal(rsp, errors.Wrapf(err, "cannot get observed composite resource from %T", req))
		return rsp, nil
	}

	dxr, err := request.GetDesiredCompositeResource(req)
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot get desired composite resource"))
		return rsp, nil
	}

	dxr.Resource.SetAPIVersion(oxr.Resource.GetAPIVersion())
	dxr.Resource.SetKind(oxr.Resource.GetKind())

	primary, err := oxr.Resource.GetString(in.PrimaryField)
	if err != nil {
		if fieldpath.IsNotFound(err) {
			response.ConditionTrue(rsp, "FunctionSuccess", "Success").
				TargetCompositeAndClaim()
			f.log.Info("Primary field not found in composite resource", "field", in.PrimaryField)
			return rsp, nil
		}
		response.Fatal(rsp, errors.Wrapf(err, "cannot get primary region from field %s for %s", in.PrimaryField, oxr.Resource.GetKind()))
		return rsp, nil
	}
	secondary, err := oxr.Resource.GetString(in.SecondaryField)
	if err != nil {
		if fieldpath.IsNotFound(err) {
			response.ConditionTrue(rsp, "FunctionSuccess", "Success").
				TargetCompositeAndClaim()
			f.log.Info("Secondary field not found in composite resource",
				"field", in.SecondaryField)
			return rsp, nil
		}
		response.Fatal(rsp, errors.Wrapf(err, "cannot get secondary region from field %s for %s",
			in.PrimaryField, oxr.Resource.GetKind()))
		return rsp, nil
	}

	predefinedRegion := getPredefinedRegion(primary, secondary)

	message := fmt.Sprintf("Run with input %q:%q, %q:%q, Result: %s!",
		in.PrimaryField, primary, in.SecondaryField, secondary, predefinedRegion)
	response.Normalf(rsp, "%s", message)
	f.log.Info(message)

	if predefinedRegion != "" {
		val := structpb.Value{Kind: &structpb.Value_StringValue{StringValue: predefinedRegion}}
		response.SetContextKey(rsp, "predefinedRegion", &val)
	}

	// You can set a custom status condition on the claim. This allows you to
	// communicate with the user. See the link below for status condition
	// guidance.
	// https://github.com/kubernetes/community/blob/master/contributors/devel/sig-architecture/api-conventions.md#typical-status-properties
	response.ConditionTrue(rsp, "FunctionSuccess", "Success").
		TargetCompositeAndClaim()

	return rsp, nil
}

// getPredefinedRegion returns the predefined region for a given primary and secondary region.
func getPredefinedRegion(primary, secondary string) string {
	regionPairs := map[string]string{
		"ASIA-NORTHEAST1:ASIA-NORTHEAST2": "ASIA1",
		"EUROPE-NORTH1:EUROPE-WEST4":      "EUR4",
		"EUROPE-WEST1:EUROPE-WEST2":       "EUR5",
		"EUROPE-WEST2:EUROPE-WEST3":       "EUR7",
		"EUROPE-WEST3:EUROPE-WEST6":       "EUR8",
		"US-CENTRAL1:US-EAST1":            "NAM4",
	}

	pairKey := fmt.Sprintf("%s:%s", primary, secondary)
	reversePairKey := fmt.Sprintf("%s:%s", secondary, primary)

	if val, exists := regionPairs[pairKey]; exists {
		return val
	} else if val, exists := regionPairs[reversePairKey]; exists {
		return val
	}
	return ""
}
