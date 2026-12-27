package generators

import (
	"fmt"
	"strings"

	"exim-backend/internal/models"
	"exim-backend/internal/utils"
)

// DestinationContext represents the canonical resolved route and destination country for a document.
type DestinationContext struct {
	CountryCode      string
	CountryName      string
	PortOfDischarge  string
	PortOfLoading    string
	FinalDestination string
}

// ResolveDestinationContext resolves authoritative destination country and route ports
// across ExtraData, Shipment, Product (Deal), Lead, and Firm defaults without stale fallback leaks.
func ResolveDestinationContext(ctx *GenerationContext) DestinationContext {
	if ctx == nil {
		return DestinationContext{}
	}

	pol := strings.TrimSpace(ctx.ExtraData["port_of_loading"])
	if pol == "" && ctx.Shipment != nil {
		pol = strings.TrimSpace(ctx.Shipment.PortOfLoading)
	}
	if pol == "" {
		pol = strings.TrimSpace(ctx.Product.LoadingPort)
	}
	if pol == "" {
		pol = strings.TrimSpace(ctx.FirmProfile.DefaultLoadingPort)
	}

	pod := strings.TrimSpace(ctx.ExtraData["port_of_discharge"])
	if pod == "" {
		pod = strings.TrimSpace(ctx.ExtraData["port_of_destination"])
	}
	if pod == "" && ctx.Shipment != nil {
		pod = strings.TrimSpace(ctx.Shipment.PortOfDischarge)
	}
	if pod == "" {
		pod = strings.TrimSpace(ctx.Product.DestinationPort)
	}

	rawCountry := strings.TrimSpace(ctx.ExtraData["destination_country"])
	if rawCountry == "" {
		rawCountry = strings.TrimSpace(ctx.Product.DestinationCountry)
	}
	if rawCountry == "" {
		rawCountry = strings.TrimSpace(ctx.Lead.BuyerCountry)
	}
	if rawCountry == "" {
		rawCountry = strings.TrimSpace(ctx.ExtraData["buyer_country"])
	}
	if rawCountry == "" && pod != "" {
		parts := strings.Split(pod, ",")
		if len(parts) > 1 {
			rawCountry = strings.TrimSpace(parts[len(parts)-1])
		}
	}

	code := utils.NormalizeCountry(rawCountry)
	name := GetCountryName(code)
	if name == "" {
		name = rawCountry
	}

	finalDest := pod
	if finalDest == "" {
		finalDest = name
	} else if name != "" && !strings.Contains(strings.ToUpper(finalDest), strings.ToUpper(name)) && (code == "" || !strings.Contains(strings.ToUpper(finalDest), strings.ToUpper(code))) {
		finalDest = fmt.Sprintf("%s, %s", finalDest, name)
	}

	return DestinationContext{
		CountryCode:      code,
		CountryName:      name,
		PortOfDischarge:  pod,
		PortOfLoading:    pol,
		FinalDestination: finalDest,
	}
}

func GetCountryName(code string) string {
	return utils.GetCountryName(code)
}

func GetTaxLabelsByCountry(countryCode string) []string {
	switch countryCode {
	case "IN":
		return []string{"IEC Code", "GSTIN", "AD Code"}
	case "US":
		return []string{"EIN"}
	case "GB":
		return []string{"VAT Registration", "EORI Number"}
	case "AE":
		return []string{"TRN Number", "Trade License"}
	case "AU":
		return []string{"ABN Number"}
	case "DE":
		return []string{"Ust-IdNr (VAT ID)", "Steuer-ID"}
	case "FR":
		return []string{"SIRET / SIREN"}
	case "IT":
		return []string{"Partita IVA"}
	case "ES":
		return []string{"NIF / CIF"}
	case "NL":
		return []string{"BTW-id (VAT)", "KVK Number"}
	case "BE":
		return []string{"TVA (VAT)"}
	case "PL":
		return []string{"NIP / VAT"}
	case "PT":
		return []string{"NIF / NIPC"}
	case "SE":
		return []string{"VAT / Org No"}
	case "DK":
		return []string{"CVR Number"}
	case "FI":
		return []string{"ALV / Y-tunnus"}
	case "AT":
		return []string{"UID (VAT ID)"}
	case "IE":
		return []string{"VAT Number"}
	case "CN":
		return []string{"USCI Number"}
	case "SG":
		return []string{"UEN Number"}
	case "JP":
		return []string{"Corporate No.", "JCT Number"}
	case "KR":
		return []string{"BRN Number", "PCCC Code"}
	case "BR":
		return []string{"CNPJ", "State Reg (IE)"}
	case "CA":
		return []string{"Business No (BN)", "RM Number"}
	case "MX":
		return []string{"RFC Number"}
	case "AR":
		return []string{"CUIT Number"}
	case "SA":
		return []string{"CR Number", "VAT / TRN"}
	case "ZA":
		return []string{"Income Tax No.", "VAT Number"}
	case "NG":
		return []string{"TIN Number"}
	case "KE":
		return []string{"PIN Number"}
	case "PK":
		return []string{"NTN / FTN"}
	case "ID":
		return []string{"NPWP"}
	case "MY":
		return []string{"TIN Number", "BRN / MyCoID"}
	case "VN":
		return []string{"MST (Tax Code)"}
	case "RU":
		return []string{"INN Number", "KPP Code"}
	case "TR":
		return []string{"VKN (Corporate)"}
	default:
		return []string{"National Tax ID", "Business Registration No"}
	}
}

func GetTaxValuesByCountry(f *models.FirmProfile) []string {
	var values []string
	if f.TaxId1 != "" {
		values = append(values, f.TaxId1)
	}
	if f.TaxId2 != "" {
		values = append(values, f.TaxId2)
	}
	if f.TaxId3 != "" {
		values = append(values, f.TaxId3)
	}

	if len(values) == 0 {
		switch f.FirmCountry {
		case "IN":
			if f.IECCode != "" || f.GSTIN != "" || f.ADCode != "" {
				return []string{f.IECCode, f.GSTIN, f.ADCode}
			}
		case "US":
			if f.EinNumber != "" {
				return []string{f.EinNumber}
			}
		case "GB":
			if f.VatNumber != "" || f.EoriNumber != "" {
				return []string{f.VatNumber, f.EoriNumber}
			}
		case "AE":
			if f.TrnNumber != "" || f.GenericTradeLicense != "" {
				return []string{f.TrnNumber, f.GenericTradeLicense}
			}
		case "AU":
			if f.AbnNumber != "" {
				return []string{f.AbnNumber}
			}
		default:
			if f.GenericTaxId != "" || f.GenericTradeLicense != "" {
				return []string{f.GenericTaxId, f.GenericTradeLicense}
			}
		}
	}

	return values
}

func ValidateCommon(product models.LeadProduct, lead models.Lead, firm models.FirmProfile) []models.ValidationError {
	var errors []models.ValidationError
	addErr := func(field, curr, fixLoc, msg string) {
		errors = append(errors, models.ValidationError{
			FieldName:    field,
			CurrentValue: curr,
			FixLocation:  fixLoc,
			Message:      msg,
		})
	}

	if firm.CompanyName == "" {
		addErr("Company Name", "", "Firm Profile → Company Name", "Cannot be empty")
	}
	if firm.CompanyAddress == "" {
		addErr("Company Address", "", "Firm Profile → Address", "Cannot be empty")
	}
	if product.OriginCountry == "" {
		addErr("Origin Country", "", "Deal → Origin Country", "Cannot be empty")
	}
	if product.DestinationCountry == "" {
		addErr("Destination Country", "", "Deal → Destination Country", "Cannot be empty")
	}
	return errors
}

func GetBuyerTaxLabel(countryCode string) string {
	switch countryCode {
	case "AF":
		return "TIN"
	case "AL":
		return "NIPT"
	case "DZ":
		return "NIF"
	case "AD":
		return "NRT"
	case "AO":
		return "NIF"
	case "AG":
		return "TIN"
	case "AR":
		return "CUIT"
	case "AM":
		return "TIN"
	case "AU":
		return "ABN"
	case "AT":
		return "UID"
	case "AZ":
		return "VÖEN"
	case "BS":
		return "TIN"
	case "BH":
		return "TRN"
	case "BD":
		return "BIN"
	case "BB":
		return "TIN"
	case "BY":
		return "UNP"
	case "BE":
		return "TVA"
	case "BZ":
		return "TIN"
	case "BJ":
		return "IFU"
	case "BT":
		return "TPN"
	case "BO":
		return "NIT"
	case "BA":
		return "JIB"
	case "BW":
		return "TIN"
	case "BR":
		return "CNPJ"
	case "BN":
		return "TIN"
	case "BG":
		return "VAT"
	case "BF":
		return "IFU"
	case "BI":
		return "NIF"
	case "CV":
		return "NIF"
	case "KH":
		return "TIN"
	case "CM":
		return "NIU"
	case "CA":
		return "BN"
	case "CF":
		return "NIF"
	case "TD":
		return "NIF"
	case "CL":
		return "RUT"
	case "CN":
		return "USCC"
	case "CO":
		return "NIT"
	case "KM":
		return "NIF"
	case "CG":
		return "NIU"
	case "CR":
		return "NITE"
	case "HR":
		return "OIB"
	case "CU":
		return "NIT"
	case "CY":
		return "TIC"
	case "CZ":
		return "DIČ"
	case "CD":
		return "Numéro Impôt"
	case "DK":
		return "CVR"
	case "DJ":
		return "NIF"
	case "DM":
		return "TIN"
	case "DO":
		return "RNC"
	case "EC":
		return "RUC"
	case "EG":
		return "TRN"
	case "SV":
		return "NIT"
	case "GQ":
		return "NIF"
	case "ER":
		return "TIN"
	case "EE":
		return "KMKR"
	case "SZ":
		return "TIN"
	case "ET":
		return "TIN"
	case "FJ":
		return "TIN"
	case "FI":
		return "Y-tunnus"
	case "FR":
		return "TVA"
	case "GA":
		return "NIF"
	case "GM":
		return "TIN"
	case "GE":
		return "TIC"
	case "DE":
		return "USt-IdNr"
	case "GH":
		return "TIN"
	case "GR":
		return "AFM"
	case "GD":
		return "TIN"
	case "GT":
		return "NIT"
	case "GN":
		return "NIF"
	case "GW":
		return "NIF"
	case "GY":
		return "TIN"
	case "HT":
		return "NIF"
	case "HN":
		return "RTN"
	case "HU":
		return "Adószám"
	case "IS":
		return "VSK"
	case "IN":
		return "GSTIN"
	case "ID":
		return "NPWP"
	case "IR":
		return "TIN"
	case "IQ":
		return "TIN"
	case "IE":
		return "VAT"
	case "IL":
		return "VAT"
	case "IT":
		return "Partita IVA"
	case "JM":
		return "TRN"
	case "JP":
		return "Corporate No."
	case "JO":
		return "TIN"
	case "KZ":
		return "BIN"
	case "KE":
		return "PIN"
	case "KI":
		return "TIN"
	case "KP":
		return "TIN"
	case "KR":
		return "BRN"
	case "KW":
		return "TIN"
	case "KG":
		return "INN"
	case "LA":
		return "TIN"
	case "LV":
		return "PVN"
	case "LB":
		return "MOF"
	case "LS":
		return "TIN"
	case "LR":
		return "TIN"
	case "LY":
		return "TIN"
	case "LI":
		return "MWST"
	case "LT":
		return "PVM"
	case "LU":
		return "TVA"
	case "MG":
		return "NIF"
	case "MW":
		return "TPIN"
	case "MY":
		return "TIN"
	case "MV":
		return "TIN"
	case "ML":
		return "NINA"
	case "MT":
		return "VAT"
	case "MH":
		return "TIN"
	case "MR":
		return "NIF"
	case "MU":
		return "BRN"
	case "MX":
		return "RFC"
	case "FM":
		return "TIN"
	case "MD":
		return "IDNO"
	case "MC":
		return "TVA"
	case "MN":
		return "TTD"
	case "ME":
		return "PIB"
	case "MA":
		return "ICE"
	case "MZ":
		return "NUIT"
	case "MM":
		return "TIN"
	case "NA":
		return "TIN"
	case "NR":
		return "TIN"
	case "NP":
		return "PAN"
	case "NL":
		return "BTW-id"
	case "NZ":
		return "NZBN"
	case "NI":
		return "RUC"
	case "NE":
		return "NIF"
	case "NG":
		return "TIN"
	case "MK":
		return "EDB"
	case "NO":
		return "Org.nr"
	case "OM":
		return "CRN"
	case "PK":
		return "NTN"
	case "PW":
		return "TIN"
	case "PA":
		return "RUC"
	case "PG":
		return "TIN"
	case "PY":
		return "RUC"
	case "PE":
		return "RUC"
	case "PH":
		return "TIN"
	case "PL":
		return "NIP"
	case "PT":
		return "NIPC"
	case "QA":
		return "TIN"
	case "RO":
		return "CUI"
	case "RU":
		return "INN"
	case "RW":
		return "TIN"
	case "KN":
		return "TIN"
	case "LC":
		return "TIN"
	case "VC":
		return "TIN"
	case "WS":
		return "TIN"
	case "SM":
		return "COE"
	case "ST":
		return "NIF"
	case "SA":
		return "TIN"
	case "SN":
		return "NINEA"
	case "RS":
		return "PIB"
	case "SC":
		return "TIN"
	case "SL":
		return "TIN"
	case "SG":
		return "UEN"
	case "SK":
		return "IČO"
	case "SI":
		return "DDV"
	case "SB":
		return "TIN"
	case "SO":
		return "TIN"
	case "ZA":
		return "VAT"
	case "SS":
		return "TIN"
	case "ES":
		return "NIF / CIF"
	case "LK":
		return "TIN"
	case "SD":
		return "TIN"
	case "SR":
		return "TIN"
	case "SE":
		return "Org.nr"
	case "CH":
		return "UID"
	case "SY":
		return "TIN"
	case "TJ":
		return "INN"
	case "TZ":
		return "TIN"
	case "TH":
		return "TIN"
	case "TL":
		return "TIN"
	case "TG":
		return "NIF"
	case "TO":
		return "TIN"
	case "TT":
		return "BIR"
	case "TN":
		return "Matricule Fisc."
	case "TR":
		return "VKN"
	case "TM":
		return "TIN"
	case "TV":
		return "TIN"
	case "UG":
		return "TIN"
	case "UA":
		return "EDRPOU"
	case "AE":
		return "TRN"
	case "GB":
		return "VAT"
	case "US":
		return "EIN"
	case "UY":
		return "RUT"
	case "UZ":
		return "INN"
	case "VU":
		return "CT"
	case "VA":
		return "TIN"
	case "VE":
		return "RIF"
	case "VN":
		return "Tax Code"
	case "YE":
		return "TIN"
	case "ZM":
		return "TPIN"
	case "ZW":
		return "BP"
	default:
		return "Tax ID / VAT"
	}
}
