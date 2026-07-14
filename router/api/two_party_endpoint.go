package api

import (
	"errors"
	"fmt"
	"net/url"

	"github.com/openpcc/openpcc/tags"
)

const TwoPartyEndpointTagKey = "twopc-endpoint"

func TwoPartyEndpointTag(endpoint string) string {
	return TwoPartyEndpointTagKey + "=" + endpoint
}

func AddTwoPartyEndpointTag(tagSet tags.Tags, endpoint string) error {
	if endpoint == "" {
		return nil
	}
	if tagSet == nil {
		return errors.New("tag set is nil")
	}
	if err := validateTwoPartyEndpoint(endpoint); err != nil {
		return err
	}
	tagSet.RemoveKey(TwoPartyEndpointTagKey)
	return tagSet.AddTag(TwoPartyEndpointTag(endpoint))
}

func ExtractTwoPartyEndpoint(tagSet tags.Tags) (string, error) {
	values := tagSet.GetValues(TwoPartyEndpointTagKey)
	if len(values) == 0 {
		return "", nil
	}
	if len(values) > 1 {
		return "", fmt.Errorf("multiple %s tags found", TwoPartyEndpointTagKey)
	}
	if err := validateTwoPartyEndpoint(values[0]); err != nil {
		return "", err
	}
	return values[0], nil
}

func validateTwoPartyEndpoint(endpoint string) error {
	u, err := url.Parse(endpoint)
	if err != nil {
		return fmt.Errorf("invalid two-party endpoint: %w", err)
	}
	if u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("two-party endpoint must be an absolute URL, got %q", endpoint)
	}
	return nil
}
