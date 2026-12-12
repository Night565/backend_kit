package domain

import "strings"

type ProductSort string

const (
	ProductSortNew       ProductSort = "new"
	ProductSortPriceAsc  ProductSort = "price_asc"
	ProductSortPriceDesc ProductSort = "price_desc"
	ProductSortTitle     ProductSort = "title"
)

func ParseProductSort(raw string) (ProductSort, error) {
	sort := ProductSort(strings.ToLower(strings.TrimSpace(raw)))
	switch sort {
	case ProductSortNew, ProductSortPriceAsc, ProductSortPriceDesc, ProductSortTitle:
		return sort, nil
	default:
		return "", &FieldError{Field: "sort", Code: "oneof"}
	}
}

func (s ProductSort) Valid() bool {
	switch s {
	case ProductSortNew, ProductSortPriceAsc, ProductSortPriceDesc, ProductSortTitle:
		return true
	default:
		return false
	}
}

func (s ProductSort) String() string {
	return string(s)
}
