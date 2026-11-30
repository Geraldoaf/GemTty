#version 330

// Gradiente orgânico animado (aurora escura) aplicado somente aos pixels de fundo.

in vec2 fragTexCoord;
in vec4 fragColor;

uniform sampler2D texture0;
uniform vec4 colDiffuse;

uniform float u_time;
uniform vec2 u_resolution;

out vec4 finalColor;

void main() {
    vec4 base = texture(texture0, fragTexCoord);
    vec2 uv = fragTexCoord;

    vec3 defaultBG = vec3(18.0, 20.0, 26.0) / 255.0;
    float bgMask = 1.0 - smoothstep(0.03, 0.15, length(base.rgb - defaultBG));

    float t = u_time * 0.22;
    float w1 = 0.5 + 0.5 * sin(uv.x * 3.1 + t + sin(uv.y * 2.4 - t * 0.7));
    float w2 = 0.5 + 0.5 * cos(uv.y * 3.5 - t * 0.8 + cos(uv.x * 2.2 + t * 0.5));
    float w3 = 0.5 + 0.5 * sin((uv.x + uv.y) * 2.6 + t * 0.6);

    vec3 cA = vec3(0.06, 0.12, 0.22); // azul profundo
    vec3 cB = vec3(0.12, 0.07, 0.20); // violeta escuro
    vec3 cC = vec3(0.04, 0.15, 0.16); // ciano/esmeralda escuro

    vec3 aurora = mix(cA, cB, w1);
    aurora = mix(aurora, cC, w2 * 0.55);
    aurora *= (0.75 + 0.35 * w3);

    vec3 color = mix(base.rgb, max(base.rgb, aurora), bgMask * 0.85);
    finalColor = vec4(color, base.a) * colDiffuse * fragColor;
}
