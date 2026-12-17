package registry

import shared "github.com/locnguyenhuu0024/enviro-hub/protocol"

type Metrics map[string]shared.MetricType

func LoadMetrics() (Metrics, error) {
	types, err := shared.MetricTypes()
	if err != nil {
		return nil, err
	}
	metrics := make(Metrics, len(types))
	for _, metric := range types {
		metrics[metric.Key] = metric
	}
	return metrics, nil
}
