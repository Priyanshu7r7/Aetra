package service

import "exim-backend/internal/utils"

type CurrencyService = utils.CurrencyService

func NewCurrencyService() *CurrencyService {
	return utils.NewCurrencyService()
}

func GetGlobalCurrencyService() *CurrencyService {
	return utils.GetGlobalCurrencyService()
}
