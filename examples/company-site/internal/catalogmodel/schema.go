package catalogmodel

import "github.com/Night565/backend_kit/modules/catalog"

func Schema() catalog.Schema {
	minWeight := 0.0
	maxWeight := 10_000.0
	return catalog.Schema{
		Options: []catalog.OptionDefinition{
			{
				Key:   "color",
				Title: "Цвет",
				Values: []catalog.OptionValue{
					{Value: "black", Title: "Чёрный"},
					{Value: "white", Title: "Белый"},
					{Value: "blue", Title: "Синий"},
				},
			},
			{
				Key:   "size",
				Title: "Размер",
				Values: []catalog.OptionValue{
					{Value: "s", Title: "S"},
					{Value: "m", Title: "M"},
					{Value: "l", Title: "L"},
				},
			},
		},
		Attributes: []catalog.AttributeDefinition{
			{Key: "material", Title: "Материал", Type: catalog.AttributeString, Required: true},
			{Key: "weight", Title: "Вес", Type: catalog.AttributeNumber, Min: &minWeight, Max: &maxWeight, Unit: "г"},
			{Key: "season", Title: "Сезон", Type: catalog.AttributeEnum, Values: []string{"summer", "winter", "demi"}},
		},
	}
}
