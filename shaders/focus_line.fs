#version 330

// Modo foco: destaca suavemente a linha atual do cursor e escurece levemente o restante.

in vec2 fragTexCoord;
in vec4 fragColor;

uniform sampler2D texture0;
uniform vec4 colDiffuse;

uniform vec2 u_resolution;
uniform vec4 u_cursor; // x, y, w, h em pixels (origem topo-esquerdo)

out vec4 finalColor;

void main() {
    vec4 base = texture(texture0, fragTexCoord);
    vec3 color = base.rgb;

    if (u_cursor.w > 0.0) {
        vec2 px = vec2(fragTexCoord.x * u_resolution.x, (1.0 - fragTexCoord.y) * u_resolution.y);
        float curCenterY = u_cursor.y + u_cursor.w * 0.5;
        float dy = abs(px.y - curCenterY);

        // Faixa sutil na linha ativa
        float lineBand = 1.0 - smoothstep(u_cursor.w * 0.45, u_cursor.w * 0.85, dy);
        color += vec3(0.035, 0.045, 0.065) * lineBand;

        // Atenuação progressiva para linhas distantes (mantém tudo legível)
        float dim = mix(1.0, 0.78, smoothstep(u_cursor.w * 2.0, u_resolution.y * 0.45, dy));
        color *= dim;
    }

    finalColor = vec4(color, base.a) * colDiffuse * fragColor;
}
