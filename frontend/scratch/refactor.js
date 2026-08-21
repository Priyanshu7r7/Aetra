const fs = require('fs');
const path = require('path');

const SKIP_KEYWORDS = ['Three.js', 'globe', 'canvas', 'WebGL', '.globe-container', '.canvas-wrapper', '.trade-arc'];

function walkDir(dir, callback) {
    fs.readdirSync(dir).forEach(f => {
        let dirPath = path.join(dir, f);
        let isDirectory = fs.statSync(dirPath).isDirectory();
        isDirectory ? walkDir(dirPath, callback) : callback(path.join(dir, f));
    });
}

function refactorFile(filePath) {
    if (!filePath.endsWith('.css')) return;
    
    let content = fs.readFileSync(filePath, 'utf8');
    
    // Check skip keywords
    for (const keyword of SKIP_KEYWORDS) {
        if (content.includes(keyword)) {
            console.log(`Skipping ${filePath} due to keyword ${keyword}`);
            return;
        }
    }

    let lines = content.split('\n');
    let insideSelectors = [];
    let currentSelector = "";
    
    for (let i = 0; i < lines.length; i++) {
        let line = lines[i];
        
        // Basic block tracking
        if (line.includes('{') && !line.includes('}')) {
            let sel = line.split('{')[0].trim();
            if (sel) currentSelector = sel;
            insideSelectors.push(currentSelector);
        } else if (line.includes('{') && line.includes('}')) {
             let sel = line.split('{')[0].trim();
             currentSelector = sel;
             // it's a one-liner block, don't push to stack but set active
        }
        
        let activeSelector = insideSelectors.length > 0 ? insideSelectors[insideSelectors.length - 1] : (line.includes('{') && line.includes('}') ? currentSelector : "");
        
        let isInput = activeSelector.match(/(input|textarea|select|\.search-input)/i) && !activeSelector.includes('::placeholder');
        let isPlaceholder = activeSelector.includes('::placeholder');
        let isCardOrContainer = activeSelector.match(/(\.card|\.container|\.panel|\.f-field)/i) && !isInput;
        let isModalOverlay = activeSelector.match(/\.modal-overlay/i);
        let isModalContainer = activeSelector.match(/\.modal-card|\.modal-container/i);
        let isTableRowHover = activeSelector.match(/(tr:hover|\.table-row:hover)/i);
        let isSidebar = activeSelector.match(/\.sidebar/i) && !activeSelector.match(/\.sidebar-/i);
        let isNavItem = activeSelector.match(/\.nav-item/i) && !activeSelector.includes('.active');
        let isNavItemActive = activeSelector.match(/\.nav-item\.active/i);
        
        // Context specific replacements
        if (isInput) {
            line = line.replace(/background(-color)?:\s*[^;!]+(!important)?;/gi, 'background: var(--input-bg)$2;');
            if (!activeSelector.match(/(:focus|\.error|\.active)/i)) {
                line = line.replace(/border:\s*1px solid rgba\(255,\s*255,\s*255,\s*0\.10\);/gi, 'border: 1px solid var(--input-border);');
                line = line.replace(/border:\s*1px solid rgba\(255,\s*255,\s*255,\s*0\.08\);/gi, 'border: 1px solid var(--input-border);');
                line = line.replace(/border-color:\s*rgba\(255,\s*255,\s*255,\s*0\.[0-9]+\);/gi, 'border-color: var(--input-border);');
            }
            line = line.replace(/(?<!-)color:\s*[^;!]+(!important)?;/gi, 'color: var(--input-text)$1;');
            line = line.replace(/-webkit-text-fill-color:\s*[^;!]+(!important)?;/gi, '-webkit-text-fill-color: var(--input-text)$1;');
        } else if (isPlaceholder) {
            line = line.replace(/(?<!-)color:\s*[^;!]+(!important)?;/gi, 'color: var(--input-placeholder)$1;');
        } else if (isSidebar) {
            line = line.replace(/background(-color)?:\s*(#0A0D14|rgba\(10,\s*10,\s*15,\s*0.98\));/gi, 'background: var(--sidebar-bg);');
        } else if (isNavItemActive) {
            line = line.replace(/(?<!-)color:\s*#fff;/gi, 'color: var(--sidebar-text-active);');
            line = line.replace(/(?<!-)color:\s*rgba\(255,\s*255,\s*255,\s*0\.9[20]\);/gi, 'color: var(--sidebar-text-active);');
            line = line.replace(/background:\s*rgba\([^\)]+\);/gi, 'background: var(--sidebar-item-active-bg);');
        } else if (isNavItem) {
            line = line.replace(/(?<!-)color:\s*rgba\(255,\s*255,\s*255,\s*0\.5[50]\);/gi, 'color: var(--sidebar-text);');
        } else if (isTableRowHover) {
            line = line.replace(/background(-color)?:\s*rgba\(255,\s*255,\s*255,\s*0\.02\);/gi, 'background: var(--table-row-hover);');
        } else if (isModalOverlay) {
            line = line.replace(/background:\s*rgba\([^;]+;/gi, 'background: var(--modal-overlay);');
        } else if (isModalContainer) {
            if (line.match(/box-shadow:\s*0 20px 60px rgba\(0,\s*0,\s*0,\s*0\.50\)/)) {
                line = line.replace(/box-shadow:\s*[^;]+;/gi, 'box-shadow: var(--shadow-modal);');
            }
        } else if (isCardOrContainer) {
            line = line.replace(/background(-color)?:\s*#181C27;/gi, 'background: var(--bg-card);');
            line = line.replace(/border:\s*1px solid rgba\(255,\s*255,\s*255,\s*0\.07\);/gi, 'border: 1px solid var(--border-default);');
            if (line.match(/box-shadow:\s*0 2px 12px rgba\(0,\s*0,\s*0,\s*[0-9.]+\);/gi)) {
                line = line.replace(/box-shadow:\s*[^;]+;/gi, 'box-shadow: var(--shadow-card);');
            }
        }
        
        // Global exact match replacements
        line = line.replace(/#0F1117/gi, 'var(--bg-page)');
        line = line.replace(/#181C27/gi, 'var(--bg-card)');
        line = line.replace(/#1E2335/gi, 'var(--bg-card-hover)');
        line = line.replace(/rgba\(255,\s*255,\s*255,\s*0\.04\)/gi, 'var(--bg-inset)');
        line = line.replace(/rgba\(255,\s*255,\s*255,\s*0\.07\)/gi, 'var(--border-default)');
        line = line.replace(/#0A0D14/gi, 'var(--sidebar-bg)');
        
        let colorRegex1 = /(?<!-)color:\s*(rgba\(255,\s*255,\s*255,\s*0\.9[02]\)|white|#fff|#ffffff)( *!important)? *;/gi;
        line = line.replace(colorRegex1, 'color: var(--text-primary)$2;');
        
        let colorRegex2 = /(?<!-)color:\s*rgba\(255,\s*255,\s*255,\s*0\.5[05]\)( *!important)? *;/gi;
        line = line.replace(colorRegex2, 'color: var(--text-secondary)$1;');
        
        let colorRegex3 = /(?<!-)color:\s*rgba\(255,\s*255,\s*255,\s*0\.3[05]\)( *!important)? *;/gi;
        line = line.replace(colorRegex3, 'color: var(--text-tertiary)$1;');

        lines[i] = line;
        
        if (line.includes('}') && !line.includes('{')) {
            insideSelectors.pop();
        }
    }
    
    fs.writeFileSync(filePath, lines.join('\n'));
}

walkDir('/home/yakuza/revoxim/frontend/src/app', refactorFile);
refactorFile('/home/yakuza/revoxim/frontend/src/styles.css');
console.log('Refactoring complete.');
