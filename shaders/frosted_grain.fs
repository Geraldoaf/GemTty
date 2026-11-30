#version 330

// Vidro fosco / acrílico: granulação fina aplicada apenas no fundo + micro borda luminosa.

in vec2 fragTexCoord;
in vec4 fragColor;

uniform sampler2D texture0;
uniform vec4 colDiffuse;

uniform vec2 u_resolution;
uniform float u_opacity;

out vec4 finalColor;

float hash12(vec2 p) {
    vec3 p3 = fract(vec3(p.xyx) * 0.1031);
    p3 += dot(p3, p3.yzx + 33.33);
    return fract((p3.x + p3.y) * p3.z);
}

void main() {
    vec4 base = texture(texture0, fragTexCoord);
    vec2 px = vec2(fragTexCoord.x * u_resolution.x, (1.0 - fragTexCoord.y) * u_resolution.y);

    // Detecta pixels de fundo padrão (escuros) para não granular o texto
    vec3 defaultBG = vec3(18.0, 20.0, 26.0) / 255.0;
    float bgMask = 1.0 - smoothstep(0.03, 0.14, length(base.rgb - defaultBG));

    // Grão sutil estático (estilo vidro jateado)
    float grain = (hash12(floor(px)) - 0.5) * 0.055;
    vec3 color = base.rgb + vec3(grain) * bgMask;

    // Brilho frio bem suave no topo (simulando luz ambiente no vidro)
    float topSheen = exp(-px.y / max(u_resolution.y * 0.35, 1.0)) * 0.045 * bgMask;
    color += vec3(0.55, 0.72, 1.0) * topSheen;

    // Borda interna sutil de 1px
    float edgeX = min(px.x, u_resolution.x - 1.0 - px.x);
    float edgeY = min(px.y, u_resolution.y - 1.0 - px.y);
    float edge = 1.0 - smoothstep(0.0, 1.5, min(edgeX, edgeY));
    color = mix(color, color + vec3(0.18, 0.22, 0.30), edge * 0.55);

    finalColor = vec4(color, base.a) * colDiffuse * fragColor;
}
