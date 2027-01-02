// Writes icons.json from the installed lucide-react: each icon's shapes by
// name, and for a name it had before, its name now.
import { writeFileSync } from 'node:fs';
import icons from 'lucide-react/dynamicIconImports.mjs';

const lines = await Promise.all(
    Object.entries(icons).map(async ([name, load]) => {
        const icon = (await load()).__iconData;
        const shapes = icon.node.map(([tag, attributes]) => [tag, { ...attributes, key: undefined }]);
        return `${JSON.stringify(name)}:${JSON.stringify(icon.name === name ? shapes : icon.name)}`;
    }),
);
writeFileSync(new URL('icons.json', import.meta.url), `{\n${lines.sort().join(',\n')}\n}\n`);
