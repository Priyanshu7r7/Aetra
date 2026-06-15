import { Injectable } from '@angular/core';
import * as Tesseract from 'tesseract.js';
import { BehaviorSubject, Observable } from 'rxjs';

export interface OcrResult {
  text: string;
  confidence: number;
}

export interface GapAnalysisResult {
  valid: boolean;
  warnings: string[];
  matches: string[];
}

@Injectable({
  providedIn: 'root'
})
export class LocalOcrService {

  private isProcessingSubject = new BehaviorSubject<boolean>(false);
  public isProcessing$: Observable<boolean> = this.isProcessingSubject.asObservable();

  constructor() { }

  /**
   * Processes a document (image) entirely in the user's browser using WebAssembly.
   * Zero server cost, 100% privacy.
   */
  async extractText(file: File): Promise<OcrResult> {
    this.isProcessingSubject.next(true);
    try {
      // In a real app, if the file is a PDF, we would first render the PDF pages to a canvas
      // and pass the canvas to Tesseract. For this implementation, we assume image inputs
      // or that the wrapper handles PDF->Image conversion.
      const result = await Tesseract.recognize(
        file,
        'eng',
        { logger: m => console.log(m) }
      );

      return {
        text: result.data.text,
        confidence: result.data.confidence
      };
    } catch (error) {
      console.error('OCR Processing Failed:', error);
      throw error;
    } finally {
      this.isProcessingSubject.next(false);
    }
  }

  /**
   * Compares the extracted text against the required Deal/Product attributes.
   * This is the "Smart Auditor" Godmode feature.
   */
  performGapAnalysis(ocrText: string, expectedData: any): GapAnalysisResult {
    const analysis: GapAnalysisResult = { valid: true, warnings: [], matches: [] };
    const normalizedText = ocrText.toLowerCase();

    // Example checks based on Archetype CategoryData schema
    if (expectedData.origin_country) {
      if (!normalizedText.includes(expectedData.origin_country.toLowerCase())) {
        analysis.valid = false;
        analysis.warnings.push(`Mismatch: Expected Origin Country '${expectedData.origin_country}' not found in document.`);
      } else {
        analysis.matches.push(`Verified Origin Country: ${expectedData.origin_country}`);
      }
    }

    if (expectedData.moisture_content) {
      // Regex to find moisture percentages like "12%", "12.5 %"
      const moistureRegex = /(?:moisture|h2o).{0,15}?(\d{1,2}(?:\.\d+)?)\s*%/i;
      const match = normalizedText.match(moistureRegex);
      if (match) {
        const docMoisture = parseFloat(match[1]);
        if (docMoisture > expectedData.moisture_content) {
          analysis.valid = false;
          analysis.warnings.push(`Violation: Document moisture content (${docMoisture}%) exceeds contracted maximum (${expectedData.moisture_content}%).`);
        } else {
          analysis.matches.push(`Verified Moisture Content: ${docMoisture}% (Under max ${expectedData.moisture_content}%)`);
        }
      } else {
         analysis.warnings.push(`Warning: Could not detect Moisture Content in document.`);
      }
    }

    if (expectedData.animal_breed) {
      if (!normalizedText.includes(expectedData.animal_breed.toLowerCase())) {
        analysis.warnings.push(`Mismatch: Expected Animal Breed '${expectedData.animal_breed}' not found.`);
      } else {
         analysis.matches.push(`Verified Animal Breed: ${expectedData.animal_breed}`);
      }
    }

    return analysis;
  }
}
