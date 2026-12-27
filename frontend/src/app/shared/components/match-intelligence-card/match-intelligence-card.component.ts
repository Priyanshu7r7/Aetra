import { Component, Input, Output, EventEmitter } from '@angular/core';
import { CommonModule } from '@angular/common';
import { SanctionsScreeningLog } from '../../../core/models/sanctions-screening-log.interface';

@Component({
  selector: 'app-match-intelligence-card',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './match-intelligence-card.component.html',
  styleUrls: ['./match-intelligence-card.component.scss']
})
export class MatchIntelligenceCardComponent {
  @Input() screeningLog!: SanctionsScreeningLog;
  @Output() overrideRequested = new EventEmitter<SanctionsScreeningLog>();
  @Output() cancelRequested = new EventEmitter<void>();

  private datasetMapping: { [key: string]: string } = {
    'us_ofac_sdn': 'US OFAC Specially Designated Nationals (SDN) List',
    'us_trade_csl': 'US Trade Consolidated Screening List (BIS Entity / DPL / UVL / MEU / SSI)',
    'uk_fcdo_sanctions': 'UK FCDO Sanctions List',
    'eu_fsf_sanctions': 'European Union Financial Sanctions (FSF)',
    'eu_fsf': 'European Union Financial Sanctions',
    'un_sc_consolidated': 'United Nations Security Council Consolidated List',
    'un_sc_sanctions': 'United Nations Security Council Sanctions',
    'ca_sema_sanctions': 'Canada Autonomous Sanctions List (SEMA)',
    'ch_seco_sanctions': 'Switzerland SECO Sanctions List',
    'au_dfat_sanctions': 'Australia DFAT Consolidated Sanctions List'
  };

  private programMapping: { [key: string]: string } = {
    'UKRAINE-EO14024': 'Russia / Ukraine War Sanctions (2022)',
    'RUSSIA-EO14024': 'Russia Sanctions',
    'IRAN': 'Iran Sanctions',
    'SDGT': 'Global Terrorism Sanctions',
    'SDN': 'Specially Designated Nationals',
    'DPRK': 'North Korea Sanctions',
    'CUBA': 'Cuba Sanctions'
  };

  get similarityScore(): number {
    return this.screeningLog?.score ? Math.round(this.screeningLog.score * 100) : 0;
  }

  get datasetsList(): string[] {
    if (!this.screeningLog?.matched_datasets || this.screeningLog.matched_datasets.length === 0) {
      return ['Unknown Dataset'];
    }
    return this.screeningLog.matched_datasets.map((d: string) => this.datasetMapping[d] || this.formatDatasetName(d));
  }

  private formatDatasetName(dataset: string): string {
    let cleanName = dataset.replace(/^ext_|^ext-/, '');
    const words = cleanName.split(/_|-/);
    const acronyms = ['ofac', 'eu', 'un', 'us', 'uk', 'dfat', 'icij', 'csl', 'sdn', 'firds', 'ua', 'au', 'nz', 'ca'];
    
    return words.map(word => {
      const lower = word.toLowerCase();
      if (acronyms.includes(lower)) {
        return word.toUpperCase();
      }
      return word.charAt(0).toUpperCase() + word.slice(1).toLowerCase();
    }).join(' ');
  }

  get mappedPrograms(): { code: string, label: string }[] {
    if (!this.screeningLog?.matched_programs) return [];
    return this.screeningLog.matched_programs.map((p: string) => ({
      code: p,
      label: this.programMapping[p] || p
    }));
  }

  get countriesList(): string[] {
    if (!this.screeningLog?.matched_countries || this.screeningLog.matched_countries.length === 0) {
      return [];
    }
    return this.screeningLog.matched_countries;
  }

  get isMatch(): boolean {
    return this.screeningLog?.result === 'MATCH';
  }

  get isPossible(): boolean {
    return this.screeningLog?.result === 'POSSIBLE';
  }

  get isUboMatch(): boolean {
    return this.screeningLog?.ofac50_status === 'MATCH';
  }

  get entityTypeLabel(): string {
    if (!this.screeningLog?.entity_type) return 'entity';
    return this.screeningLog.entity_type.toLowerCase().replace('_', ' ');
  }

  requestOverride() {
    this.overrideRequested.emit(this.screeningLog);
  }

  cancel() {
    this.cancelRequested.emit();
  }
}
