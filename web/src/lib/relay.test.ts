import { expect, test } from 'bun:test';
import { setup } from './relay.ts';

// A deploy tool names the project itself and writes the folder anew; the updater has to follow both.
test('the updater keeps to the project it is part of, and starts over when its folder is gone', () => {
	const { compose } = setup('https://example.test', 'relay.test:25560', 'CODE');
	expect(compose).toContain('COMPOSE_PROJECT_NAME: ${COMPOSE_PROJECT_NAME}');
	expect(compose).toContain('ls /relay/*compose.y*ml >/dev/null 2>&1 || exit 1;');
});
