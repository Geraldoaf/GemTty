#version 330

// CRT curvado: leve distorção de barril, cantos arredondados, scanlines e reflexo sutil no vidro.

in vec2 fragTexCoord;
in vec4 fragColor;

uniform sampler2D texture0;
uniform vec4 colDiffuse;

uniform vec2 u_resolution;

out vec4 finalColor;

void main() {
    vec2 centered = fragTexCoord * 2.0 - 1.0;

    // Leve curvatura de tubo CRT (mantendo texto legível nos cantos)
    vec2 offset = centered.yx * 0.20;
    vec2 warped = centered + centered * (offset * offset);
    vec2 uv = warped * 0.5 + 0.5;

    // Fora da tela curvada -> moldura escura opaca
    if (uv.x < 0.0 || uv.x > 1.0 || uv.y < 0.0 || uv.y > 1.0) {
        finalColor = vec4(0.03, 0.035, 0.045, 0.96);
        return;
    }

    vec2 texel = 1.0 / max(u_resolution, vec2(1.0));
    float shift = texel.x * 0.9;

    float r = texture(texture0, uv + vec2(shift, 0.0)).r;
    vec4 center = texture(texture0, uv);
    float b = texture(texture0, uv - vec2(shift, 0.0)).b;
    vec3 color = vec3(r, center.g, b);

    // Scanlines
    float scan = 0.91 + 0.09 * sin(uv.y * u_resolution.y * 3.14159265);
    color *= scan;

    // Reflexo sutil no canto superior esquerdo do vidro
    float glare = exp(-length(uv - vec2(0.18, 0.85)) * 4.5) * 0.08;
    color += vec3(0.65, 0.78, 0.95) * glare;

    // Vinheta + suavização da borda do tubo
    vec2 edge = smoothstep(0.0, 0.035, uv) * smoothstep(0.0, 0.035, 1.0 - uv);
    float tubeMask = edge.x * edge.y;
    float vig = clamp(1.0 - dot(warped, warped) * 0.18, 0.68, 1.0);
    color *= vig * mix(0.25, 1.0, tubeMask);

    finalColor = vec4(color, center.a) * colDiffuse * fragColor;
}
