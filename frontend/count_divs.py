import re
with open('/home/yakuza/aetra/frontend/src/app/shared/components/a4-document-preview/a4-document-preview.component.html', 'r') as f:
    text = f.read()
    
# Extract just the siTemplate
start = text.find('<ng-template #siTemplate>')
end = text.find('</ng-template>', start)
si_text = text[start:end]

open_divs = len(re.findall(r'<div[^>]*>', si_text))
close_divs = len(re.findall(r'</div>', si_text))
print(f"Open DIVs: {open_divs}")
print(f"Close DIVs: {close_divs}")
