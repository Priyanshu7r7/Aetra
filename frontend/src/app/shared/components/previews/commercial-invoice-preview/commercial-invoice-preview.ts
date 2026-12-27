import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { ContinuationSheetsPreviewComponent } from '../continuation-sheets-preview/continuation-sheets-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
    selector: 'app-commercial-invoice-preview',
    imports: [CommonModule, ContinuationSheetsPreviewComponent],
    templateUrl: './commercial-invoice-preview.html',
    styleUrl: './commercial-invoice-preview.css',
})
export class CommercialInvoicePreview extends BaseDocumentPreviewComponent {

    formatNumber(val: any): string {
        if (val === undefined || val === null || val === '' || val === '—') return '—';
        const num = parseFloat(String(val).replace(/[^0-9.\-]/g, ''));
        if (isNaN(num)) return String(val);
        return num.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
    }

    isSplitTT(): boolean {
        if (!this.parsedData) return false;
        return this.parsedData.is_split_tt === true ||
            this.parsedData.is_split_tt === 'true' ||
            !!(this.parsedData.deposit_amount_formatted || this.parsedData.balance_amount_formatted);
    }

    getFreightText(): string {
        if (this.parsedData?.freight_cost) return this.parsedData.freight_cost;
        const incoterm = (this.parsedData?.incoterm || '').toUpperCase().trim();
        if (['CIF', 'CFR', 'DDP', 'CPT', 'CIP', 'DAP', 'DPU'].includes(incoterm)) {
            return 'Included per ' + incoterm;
        }
        if (['FOB', 'EXW', 'FCA', 'FAS'].includes(incoterm)) {
            return 'Freight Collect';
        }
        return 'As per contract';
    }

    getInsuranceText(): string {
        if (this.parsedData?.insurance_cost) return this.parsedData.insurance_cost;
        const incoterm = (this.parsedData?.incoterm || '').toUpperCase().trim();
        if (['CIF', 'CIP', 'DDP'].includes(incoterm)) {
            return 'Included per ' + incoterm;
        }
        return 'Covered by Buyer';
    }

    getDepositAmountFormatted(): string {
        const val = this.parsedData?.deposit_amount_formatted || this.parsedData?.deposit_amount;
        if (!val) return '—';
        const str = String(val).trim();
        const curr = this.getValue('currency', 'USD');
        if (str.toUpperCase().includes(curr.toUpperCase())) return str;
        return `${curr} ${this.formatNumber(str)}`;
    }

    getBalanceAmountFormatted(): string {
        const val = this.parsedData?.balance_amount_formatted || this.parsedData?.balance_amount;
        if (!val) return '—';
        const str = String(val).trim();
        const curr = this.getValue('currency', 'USD');
        if (str.toUpperCase().includes(curr.toUpperCase())) return str;
        return `${curr} ${this.formatNumber(str)}`;
    }

    getSellerCountry(): string {
        const c = this.getValue('seller_country_name', this.getValue('seller_country', this.getValue('firm_country', 'India')));
        if (c === 'IN') return 'India';
        if (c === 'US') return 'United States of America';
        if (c === 'AE') return 'United Arab Emirates';
        return c;
    }

    getOriginCountry(): string {
        return this.getValue('origin_country', this.getValue('seller_country_name', 'United States of America'));
    }

    getMethodOfDispatch(): string {
        return this.getValue('transport_mode', this.getValue('mode_of_transport', 'Sea'));
    }

    getTypeOfShipment(): string {
        if (this.isLcl()) return 'LCL';
        return 'FCL';
    }

    getTermsOfPayment(): string {
        const base = this.getValue('payment_terms', this.getValue('payment_method', 'TT Advance'));
        if (this.isSplitTT()) {
            const depPct = this.parsedData?.deposit_percent || '30%';
            return `${depPct} DEPOSIT, BALANCE UPON BILL OF LADING (${base})`;
        }
        return base;
    }

    getMarineCoverPolicyNo(): string {
        return this.getValue('marine_policy_no', this.getValue('insurance_policy_no', 'NA'));
    }

    getLetterOfCreditNo(): string {
        return this.getValue('lc_number', this.getValue('letter_of_credit_no', 'NA'));
    }

    getBuyerNotConsignee(): string {
        const buyer = this.getValue('buyer_name', '');
        const consignee = this.getValue('consignee_name', '');
        if (buyer && consignee && buyer !== consignee && buyer !== '—') {
            return `${buyer}\n${this.getValue('buyer_address', '')}`;
        }
        return 'SAME AS CONSIGNEE';
    }

    getIncotermsFull(): string {
        const incoterm = this.getValue('incoterm', 'FOB');
        const port = this.getValue('port_of_loading', '');
        return `${incoterm} ${port}`.trim().toUpperCase();
    }

    getCurrency(): string {
        return this.getValue('currency', 'USD');
    }

    hasFtaDeclaration(): boolean {
        return !!(this.parsedData?.apply_fta_declaration === true || this.parsedData?.apply_fta_declaration === 'true');
    }

    getFtaTreatyTitle(): string {
        const treaty = this.parsedData?.fta_treaty || 'CUSTOM';
        switch (treaty) {
            case 'USMCA': return 'USMCA Rules of Origin (Annex 5-A)';
            case 'EU_REX': return 'EU REX / GSP Statement on Origin';
            case 'UK_TCA': return 'UK-EU TCA Statement on Origin';
            case 'RCEP': return 'RCEP Declaration of Origin';
            case 'INDIA_UAE_CEPA': return 'India-UAE CEPA Origin Declaration';
            default: return 'Preferential Free Trade Agreement Declaration';
        }
    }

    getFtaDeclarationText(): string {
        if (this.parsedData?.fta_declaration_text) {
            return this.parsedData.fta_declaration_text;
        }
        const treaty = this.parsedData?.fta_treaty || 'CUSTOM';
        const authNo = this.parsedData?.fta_auth_number || '[Authorization No]';
        const originCtry = this.getOriginCountry();
        const criterion = this.parsedData?.fta_origin_criterion || 'Criterion B';

        switch (treaty) {
            case 'USMCA':
                return `I certify that the goods described in this document qualify as originating goods under the rules of origin of the United States-Mexico-Canada Agreement (USMCA). The information contained on this document is true and accurate, and I assume the responsibility for proving such representations. (Origin Criterion: ${criterion}).`;
            case 'EU_REX':
                return `The exporter of the products covered by this document (Customs Authorization / REX No: ${authNo}) declares that, except where otherwise clearly indicated, these products are of ${originCtry} preferential origin according to the rules of origin of the European Union, and that the origin criterion met is ${criterion}.`;
            case 'UK_TCA':
                return `The exporter of the products covered by this document (Exporter Reference No: ${authNo}) declares that, except where otherwise clearly indicated, these products are of ${originCtry} preferential origin under the UK-EU Trade and Cooperation Agreement.`;
            case 'RCEP':
                return `The exporter of the products covered by this document (Approved Exporter No: ${authNo}) declares that, except where otherwise clearly indicated, these products satisfy the requirements to be RCEP originating goods.`;
            case 'INDIA_UAE_CEPA':
                return `The exporter of the products covered by this document (DGFT/Customs Authorization No: ${authNo}) declares that, except where otherwise clearly indicated, these products meet the rules of origin under the India-UAE Comprehensive Economic Partnership Agreement.`;
            case 'CUSTOM':
                return this.parsedData?.fta_custom_text || `The exporter of the goods covered by this document declares that these products qualify as originating under applicable Free Trade Agreement rules of origin.`;
            default:
                return `The exporter of the products covered by this document (Auth No: ${authNo}) declares that these products are of ${originCtry} preferential origin.`;
        }
    }
}
