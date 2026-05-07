export interface TaxField {
  label: string;
  key: string;
  placeholder: string;
}

export const TAX_METADATA: Record<string, TaxField[]> = {
  // --- A ---
  'AF': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer Identification Number' }],
  'AL': [{ label: 'NUIS / NIPT', key: 'tax_id_1', placeholder: 'Unique ID Number' }],
  'DZ': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Numéro d’Identification Fiscale' }],
  'AD': [{ label: 'NRT Number', key: 'tax_id_1', placeholder: 'Número de Registre Tributari' }],
  'AO': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Tax Identification Number' }],
  'AG': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'AR': [{ label: 'CUIT Number', key: 'tax_id_1', placeholder: 'Código Único de Identificación Tributaria' }],
  'AM': [{ label: 'TIN (TJVH)', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'AU': [
    { label: 'ABN Number', key: 'tax_id_1', placeholder: 'Australian Business Number' },
    { label: 'ARN Number', key: 'tax_id_2', placeholder: 'Australian Reference Number (if any)' }
  ],
  'AT': [{ label: 'UID (VAT ID)', key: 'tax_id_1', placeholder: 'e.g. ATU12345678' }],
  'AZ': [{ label: 'VÖEN Number', key: 'tax_id_1', placeholder: 'Taxpayer Identification' }],
  // --- B ---
  'BS': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax Identification' }],
  'BH': [{ label: 'TRN Number', key: 'tax_id_1', placeholder: 'Tax Registration (VAT)' }],
  'BD': [{ label: 'BIN (VAT/Tax ID)', key: 'tax_id_1', placeholder: 'Business Identification Number' }],
  'BB': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'BY': [{ label: 'UNP Number', key: 'tax_id_1', placeholder: 'Unified Business Identifier' }],
  'BE': [{ label: 'TVA (VAT)', key: 'tax_id_1', placeholder: 'Numéro de TVA' }],
  'BZ': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'BJ': [{ label: 'IFU Number', key: 'tax_id_1', placeholder: 'Identifiant Fiscal Unique' }],
  'BT': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax Identification' }],
  'BO': [{ label: 'NIT Number', key: 'tax_id_1', placeholder: 'Número de Identificacíon Tributaria' }],
  'BA': [
    { label: 'JIB Number', key: 'tax_id_1', placeholder: 'Unique ID' },
    { label: 'PIB (VAT)', key: 'tax_id_2', placeholder: 'Value Added Tax Number' }
  ],
  'BW': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'BR': [
    { label: 'CNPJ', key: 'tax_id_1', placeholder: '00.000.000/0001-00' },
    { label: 'State Reg (IE)', key: 'tax_id_2', placeholder: 'Inscrição Estadual' }
  ],
  'BN': [{ label: 'BN (Business No)', key: 'tax_id_1', placeholder: 'Business Registration' }],
  'BG': [{ label: 'VAT / EIC Code', key: 'tax_id_1', placeholder: 'Unified Identification Code' }],
  'BF': [{ label: 'IFU Number', key: 'tax_id_1', placeholder: 'Identifiant Fiscal Unique' }],
  'BI': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  // --- C ---
  'KH': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'CM': [{ label: 'NIU Number', key: 'tax_id_1', placeholder: 'Numéro d’Identifiant Unique' }],
  'CA': [
    { label: 'Business No (BN)', key: 'tax_id_1', placeholder: '9-digit ID (e.g. 123456789)' },
    { label: 'RM Number', key: 'tax_id_2', placeholder: 'Import/Export Account (RT0001)' }
  ],
  'CV': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'CF': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Identifiant Fiscal' }],
  'TD': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Identifiant Fiscal' }],
  'CL': [{ label: 'RUT Number', key: 'tax_id_1', placeholder: 'Rol Único Tributario' }],
  'CN': [{ label: 'USCI Number', key: 'tax_id_1', placeholder: 'Unified Social Credit Identifier (18 digits)' }],
  'CO': [{ label: 'NIT Number', key: 'tax_id_1', placeholder: 'Número de Identificacíon Tributaria' }],
  'KM': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'CD': [{ label: 'Id. Nat.', key: 'tax_id_1', placeholder: 'National Identification' }],
  'CG': [{ label: 'NIU Number', key: 'tax_id_1', placeholder: 'Unique ID Number' }],
  'CR': [{ label: 'Cedula Juridica', key: 'tax_id_1', placeholder: 'Legal Entity ID' }],
  'CI': [{ label: 'NCC Number', key: 'tax_id_1', placeholder: 'Compte Contribuable' }],
  'HR': [{ label: 'OIB Number', key: 'tax_id_1', placeholder: 'Personal Identification' }],
  'CU': [{ label: 'NIT Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'CY': [{ label: 'VAT / AFM', key: 'tax_id_1', placeholder: 'Tax Identification' }],
  'CZ': [
    { label: 'DIČ (Tax ID)', key: 'tax_id_1', placeholder: 'Tax Identification Number' },
    { label: 'IČO (Org ID)', key: 'tax_id_2', placeholder: 'Organization ID' }
  ],
  // --- D ---
  'DK': [{ label: 'CVR Number', key: 'tax_id_1', placeholder: 'Business Central Registry' }],
  'DJ': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'DM': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'DO': [{ label: 'RNC Number', key: 'tax_id_1', placeholder: 'Taxpayer Registry' }],
  // --- E ---
  'EC': [{ label: 'RUC Number', key: 'tax_id_1', placeholder: 'Registry of Taxpayers' }],
  'EG': [{ label: 'TRN / Tax ID', key: 'tax_id_1', placeholder: 'Tax Registration Number' }],
  'SV': [{ label: 'NIT / NRC', key: 'tax_id_1', placeholder: 'Tax Registry' }],
  'GQ': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'ER': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'EE': [{ label: 'KMKR / Reg No', key: 'tax_id_1', placeholder: 'VAT / Registration Code' }],
  'SZ': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'ET': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  // --- F ---
  'FJ': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'FI': [{ label: 'ALV / Y-tunnus', key: 'tax_id_1', placeholder: 'VAT / Business ID' }],
  'FR': [{ label: 'SIRET / SIREN', key: 'tax_id_1', placeholder: 'National Identifier (14 digits)' }],
  // --- G ---
  'GA': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'GM': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'GE': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'DE': [
    { label: 'Ust-IdNr (VAT)', key: 'tax_id_1', placeholder: 'DE123456789' },
    { label: 'Steuer-ID', key: 'tax_id_2', placeholder: 'Tax Identification Number' }
  ],
  'GH': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'GR': [{ label: 'AFM Number', key: 'tax_id_1', placeholder: 'Arithmos Forologikou Mitrou' }],
  'GD': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'GT': [{ label: 'NIT Number', key: 'tax_id_1', placeholder: 'Tax Identification' }],
  'GN': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'GW': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'GY': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  // --- H ---
  'HT': [{ label: 'NIF (TIN)', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'HN': [{ label: 'RTN Number', key: 'tax_id_1', placeholder: 'Registro Tributario Nacional' }],
  'HU': [{ label: 'Adószám (Tax ID)', key: 'tax_id_1', placeholder: 'Tax Identification' }],
  // --- I ---
  'IS': [{ label: 'Kennitala', key: 'tax_id_1', placeholder: 'National ID Number' }],
  'IN': [
    { label: 'IEC Code', key: 'tax_id_1', placeholder: 'Import/Export Code (10 digits)' },
    { label: 'GSTIN', key: 'tax_id_2', placeholder: 'Tax ID (e.g. 27AABCU1234F1Z1)' },
    { label: 'AD Code', key: 'tax_id_3', placeholder: 'Authorized Dealer Bank Code' }
  ],
  'ID': [{ label: 'NPWP', key: 'tax_id_1', placeholder: 'Taxpayer ID Number' }],
  'IR': [{ label: 'National ID', key: 'tax_id_1', placeholder: 'Company Identification Number' }],
  'IQ': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'IE': [{ label: 'VAT Number', key: 'tax_id_1', placeholder: 'Value Added Tax Registration' }],
  'IL': [{ label: 'VAT / HP No.', key: 'tax_id_1', placeholder: 'Tax Identification / Business ID' }],
  'IT': [{ label: 'Partita IVA', key: 'tax_id_1', placeholder: 'VAT Registration Number' }],
  // --- J ---
  'JM': [{ label: 'TRN Number', key: 'tax_id_1', placeholder: 'Taxpayer Registration Number' }],
  'JP': [
    { label: 'Corporate No.', key: 'tax_id_1', placeholder: '13-digit Houjin Bangou' },
    { label: 'JCT Number', key: 'tax_id_2', placeholder: 'Japanese Consumption Tax Reg' }
  ],
  'JO': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  // --- K ---
  'KZ': [{ label: 'BIN / IIN', key: 'tax_id_1', placeholder: 'Business / Personal Identifier' }],
  'KE': [{ label: 'PIN Number', key: 'tax_id_1', placeholder: 'Personal Identification Number' }],
  'KI': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'KP': [{ label: 'BRN Number', key: 'tax_id_1', placeholder: 'Business Registration' }],
  'KR': [
    { label: 'BRN Number', key: 'tax_id_1', placeholder: 'Business Reg Number (000-00-00000)' },
    { label: 'PCCC Code', key: 'tax_id_2', placeholder: 'Personal Customs Clearance Code' }
  ],
  'KW': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax Identification' }],
  'KG': [{ label: 'TIN (INN)', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  // --- L ---
  'LA': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'LV': [{ label: 'PVN / Reg No', key: 'tax_id_1', placeholder: 'VAT / Registration Number' }],
  'LB': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'LS': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'LR': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'LY': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'LI': [{ label: 'UID (VAT ID)', key: 'tax_id_1', placeholder: 'Enterprise ID' }],
  'LT': [{ label: 'PVM / Reg Code', key: 'tax_id_1', placeholder: 'VAT / Registration Code' }],
  'LU': [{ label: 'TVA (VAT)', key: 'tax_id_1', placeholder: 'Numéro de TVA' }],
  // --- M ---
  'MG': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'MW': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'MY': [
    { label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer Identification Number' },
    { label: 'BRN / MyCoID', key: 'tax_id_2', placeholder: 'Business Registration' }
  ],
  'MV': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'ML': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'MT': [{ label: 'VAT Number', key: 'tax_id_1', placeholder: 'VAT Registration' }],
  'MH': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'MR': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'MU': [
    { label: 'TAN Number', key: 'tax_id_1', placeholder: 'Tax Account Number' },
    { label: 'BRN Number', key: 'tax_id_2', placeholder: 'Business Registration' }
  ],
  'MX': [{ label: 'RFC Number', key: 'tax_id_1', placeholder: 'Registro Federal de Contribuyentes' }],
  'FM': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'MD': [{ label: 'IDNO', key: 'tax_id_1', placeholder: 'Unique Identification Number' }],
  'MC': [{ label: 'TVA (VAT)', key: 'tax_id_1', placeholder: 'VAT Number' }],
  'MN': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'ME': [{ label: 'PIB Number', key: 'tax_id_1', placeholder: 'Taxpayer Identification' }],
  'MA': [
    { label: 'ICE Number', key: 'tax_id_1', placeholder: 'Identifiant Commun de l’Entreprise' },
    { label: 'IF Number', key: 'tax_id_2', placeholder: 'Identifiant Fiscal' }
  ],
  'MZ': [{ label: 'NUIT Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'MM': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  // --- N ---
  'NA': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'NR': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'NP': [{ label: 'PAN Number', key: 'tax_id_1', placeholder: 'Permanent Account Number' }],
  'NL': [
    { label: 'BTW-id (VAT)', key: 'tax_id_1', placeholder: 'VAT Number' },
    { label: 'KVK Number', key: 'tax_id_2', placeholder: 'Trade Registry Number' }
  ],
  'NZ': [{ label: 'GST Number', key: 'tax_id_1', placeholder: 'Goods and Services Tax Number' }],
  'NI': [{ label: 'RUC Number', key: 'tax_id_1', placeholder: 'Registro Único de Contribuyentes' }],
  'NE': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'NG': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer Identification' }],
  'MK': [{ label: 'EDB Number', key: 'tax_id_1', placeholder: 'Tax Number' }],
  'NO': [{ label: 'MVA / Org No', key: 'tax_id_1', placeholder: 'VAT / Organization Number' }],
  // --- O ---
  'OM': [
    { label: 'TRN (VAT)', key: 'tax_id_1', placeholder: 'Tax Registration' },
    { label: 'TIN Number', key: 'tax_id_2', placeholder: 'Taxpayer ID' }
  ],
  // --- P ---
  'PK': [{ label: 'NTN / FTN', key: 'tax_id_1', placeholder: 'National Tax Number' }],
  'PW': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'PA': [{ label: 'RUC Number', key: 'tax_id_1', placeholder: 'Registro Único de Contribuyente' }],
  'PG': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'PY': [{ label: 'RUC Number', key: 'tax_id_1', placeholder: 'Registro Único de Contribuyente' }],
  'PE': [{ label: 'RUC Number', key: 'tax_id_1', placeholder: 'Registro Único de Contribuyentes' }],
  'PH': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID (000-000-000-000)' }],
  'PL': [{ label: 'NIP / VAT', key: 'tax_id_1', placeholder: 'Tax Identification Number' }],
  'PT': [{ label: 'NIF / NIPC', key: 'tax_id_1', placeholder: 'Número de Identificação Fiscal' }],
  'QA': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer Identification' }],
  // --- R ---
  'RO': [{ label: 'CUI / VAT', key: 'tax_id_1', placeholder: 'Unique Registration Code' }],
  'RU': [
    { label: 'INN Number', key: 'tax_id_1', placeholder: 'Tax Identification Number' },
    { label: 'KPP Code', key: 'tax_id_2', placeholder: 'Registration Reason Code' }
  ],
  'RW': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  // --- S ---
  'KN': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax Identification' }],
  'LC': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'VC': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax Identification' }],
  'WS': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'SM': [{ label: 'COE Number', key: 'tax_id_1', placeholder: 'Codice Operatore Economico' }],
  'ST': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Tax Identification' }],
  'SA': [
    { label: 'CR Number', key: 'tax_id_1', placeholder: 'Commercial Registration No.' },
    { label: 'VAT / TRN', key: 'tax_id_2', placeholder: 'Value Added Tax Registration' }
  ],
  'SN': [{ label: 'NINEA Number', key: 'tax_id_1', placeholder: 'Unique Identification' }],
  'RS': [{ label: 'PIB Number', key: 'tax_id_1', placeholder: 'Tax Identification Number' }],
  'SC': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'SL': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'SG': [{ label: 'UEN Number', key: 'tax_id_1', placeholder: 'Unique Entity Number' }],
  'SK': [
    { label: 'IČ DPH (VAT)', key: 'tax_id_1', placeholder: 'VAT Number' },
    { label: 'IČO (Org ID)', key: 'tax_id_2', placeholder: 'Organization ID' }
  ],
  'SI': [{ label: 'ID za DDV / DAV', key: 'tax_id_1', placeholder: 'VAT / Tax Number' }],
  'SB': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax Identification' }],
  'SO': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'ZA': [
    { label: 'Income Tax No.', key: 'tax_id_1', placeholder: 'SARS Reference Number' },
    { label: 'VAT Number', key: 'tax_id_2', placeholder: 'Value Added Tax Registration' }
  ],
  'SS': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'ES': [{ label: 'NIF / CIF', key: 'tax_id_1', placeholder: 'Tax Identification Code' }],
  'LK': [{ label: 'TIN / VAT', key: 'tax_id_1', placeholder: 'Taxpayer Identification' }],
  'SD': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'SR': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'SE': [{ label: 'VAT / Org No', key: 'tax_id_1', placeholder: 'Organization ID and VAT' }],
  'CH': [{ label: 'UID (IDE)', key: 'tax_id_1', placeholder: 'Enterprise Identification Number' }],
  'SY': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax Identification' }],
  // --- T ---
  'TJ': [{ label: 'TIN (INN)', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'TZ': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'TH': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID (13 digits)' }],
  'TL': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'TG': [{ label: 'NIF Number', key: 'tax_id_1', placeholder: 'Numéro d’Identification Fiscale' }],
  'TO': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Tax Identification' }],
  'TT': [{ label: 'BIR Number', key: 'tax_id_1', placeholder: 'Board of Inland Revenue' }],
  'TN': [{ label: 'Matricule Fiscal', key: 'tax_id_1', placeholder: 'Tax ID' }],
  'TR': [{ label: 'VKN (Corporate)', key: 'tax_id_1', placeholder: 'Corporate Tax Identification' }],
  'TM': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'TV': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  // --- U ---
  'UG': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'UA': [
    { label: 'EDRPOU (Org ID)', key: 'tax_id_1', placeholder: 'Legal Entity Identifier' },
    { label: 'IPN (VAT)', key: 'tax_id_2', placeholder: 'VAT Identification' }
  ],
  'AE': [
    { label: 'TRN Number', key: 'tax_id_1', placeholder: 'Tax Registration Number' },
    { label: 'Trade License', key: 'tax_id_2', placeholder: 'Registry License No.' }
  ],
  'GB': [
    { label: 'VAT Registration', key: 'tax_id_1', placeholder: 'VAT Number (e.g. GB123456789)' },
    { label: 'CRN / EORI', key: 'tax_id_2', placeholder: 'Company Reg Number or EORI' }
  ],
  'US': [
    { label: 'EIN (Employer ID)', key: 'tax_id_1', placeholder: 'Federal Tax ID (XX-XXXXXXX)' },
    { label: 'Tax ID (Other)', key: 'tax_id_2', placeholder: 'State or other business ID' }
  ],
  'UY': [{ label: 'RUT Number', key: 'tax_id_1', placeholder: 'Registro Único Tributario' }],
  'UZ': [{ label: 'TIN (INN)', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  // --- V ---
  'VU': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'VE': [{ label: 'RIF Number', key: 'tax_id_1', placeholder: 'Registro de Información Fiscal' }],
  'VN': [{ label: 'MST (Tax Code)', key: 'tax_id_1', placeholder: 'Mã Số Thuế' }],
  // --- Y ---
  'YE': [{ label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  // --- Z ---
  'ZM': [{ label: 'TPIN Number', key: 'tax_id_1', placeholder: 'Taxpayer ID' }],
  'ZW': [
    { label: 'TIN Number', key: 'tax_id_1', placeholder: 'Taxpayer Identification' },
    { label: 'BP Number', key: 'tax_id_2', placeholder: 'Business Partner Number' }
  ],

  // --- REGIONAL GROUPS (FALLBACKS) ---
  'EU_DEFAULT': [
    { label: 'VAT Number', key: 'tax_id_1', placeholder: 'National VAT Identification' },
    { label: 'EORI Number', key: 'tax_id_2', placeholder: 'Economic Operator Registration' }
  ],
  'GLOBAL_DEFAULT': [
    { label: 'National Tax ID', key: 'tax_id_1', placeholder: 'Primary Business ID' },
    { label: 'Business Registration No.', key: 'tax_id_2', placeholder: 'Official Registry Code' }
  ]
};

const EU_COUNTRIES = ['AT', 'BE', 'BG', 'CY', 'CZ', 'DE', 'DK', 'EE', 'ES', 'FI', 'FR', 'GR', 'HR', 'HU', 'IE', 'IT', 'LT', 'LU', 'LV', 'MT', 'NL', 'PL', 'PT', 'RO', 'SE', 'SI', 'SK'];

export function getTaxFieldsForCountry(countryCode: string): TaxField[] {
  if (TAX_METADATA[countryCode]) return TAX_METADATA[countryCode];
  if (EU_COUNTRIES.includes(countryCode)) return TAX_METADATA['EU_DEFAULT'];
  return TAX_METADATA['GLOBAL_DEFAULT'];
}
