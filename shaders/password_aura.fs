#version 330

// Aura de borda reativa ao modo senha (u_password_mode):
// - Uso normal: contorno ciano/azul muito discreto nas bordas da janela
// - Modo senha (u_password_mode > 0.5): borda dourada pulsante + vinheta suave de segurança

in vec2 fragTexCoord;
in vec4 fragColor;

uniform sampler2D texture0;
uniform vec4 colDiffuse;

uniform float u_time;
uniform vec2 u_resolution;
uniform float u_password_mode;

out vec4 finalColor;

void main() {
    vec4 base = texture(texture0, fragTexCoord);
    vec2 px = vec2(fragTexCoord.x * u_resolution.x, (1.0 - fragTexCoord.y) * u_resolution.y);

    float distEdge = min(min(px.x, u_resolution.x - px.x), min(px.y, u_resolution.y - px.y));
    float pulse = 0.75 + 0.25 * sin(u_time * 3.5);

    vec3 normalAura = vec3(0.30, 0.58, 0.95);
    vec3 secureAura = vec3(0.95, 0.75, 0.22);

    float isPwd = clamp(u_password_mode, 0.0, 1.0);
    vec3 auraColor = mix(normalAura, secureAura, isPwd);

    float borderLine = 1.0 - smoothstep(0.0, mix(2.0, 3.0, isPwd), distEdge);
    float innerGlow = exp(-distEdge * mix(0.055, 0.028, isPwd)) * mix(0.10, 0.28 * pulse, isPwd);

    vec3 color = base.rgb + auraColor * (borderLine * mix(0.25, 0.65, isPwd) + innerGlow);

    finalColor = vec4(color, base.a) * colDiffuse * fragColor;
}
