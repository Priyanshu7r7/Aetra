const fs = require('fs');
const path = 'src/app/shared/components/a4-document-preview/a4-document-preview.component.html';
let content = fs.readFileSync(path, 'utf8');

// Replace standard getValue: {{ getValue('KEY') }}
content = content.replace(/\{\{\s*(getValue\([^}]+\))\s*\}\}/g, (match, expr) => {
  return `<span [class.field-empty]="isDraft() && (${expr}) === '—'">{{ ${expr} }}</span>`;
});

fs.writeFileSync(path, content, 'utf8');
