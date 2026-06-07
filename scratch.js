const fs = require('fs');
const file = 'frontend/src/app/features/dashboard/dashboard.component.ts';
let code = fs.readFileSync(file, 'utf8');

code = code.replace(/    const products: any\[\] = \[\];\n/, "    const products = [{ product_name: 'General Inquiry' }];\n");

fs.writeFileSync(file, code);
