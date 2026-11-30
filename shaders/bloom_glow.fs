#version 330

// Shader de exemplo do Gemtty: Bloom suave nas cores + aura/rastro no cursor + vinheta sutil.
// Edite este arquivo com o Gemtty aberto para testar o hot-reload em tempo real!

in vec2 fragTexCoord;
in vec4 fragColor;

uniform sampler2D texture0;
uniform vec4 colDiffuse;

uniform float u_time;
uniform vec2 u_resolution;
uniform vec4 u_cursor; // x, y, w, h em pixels (origem topo-esquerdo)

out vec4 finalColor;

void main() {
    vec4 base = texture(texture0, fragTexCoord);
    vec2 px = vec2(fragTexCoord.x * u_resolution.x, (1.0 - fragTexCoord.y) * u_resolution.y);

    vec2 texel = 1.0 / u_resolution;
    vec3 blur = vec3(0.0);
    float weights[5] = float[](0.227027, 0.1945946, 0.1216216, 0.054054, 0.016216);

    blur += base.rgb * weights[0];
    for (int i = 1; i < 5; i++) {
        vec2 off = vec2(float(i) * 1.5) * texel;
        blur += texture(texture0, fragTexCoord + vec2(off.x, 0.0)).rgb * weights[i] * 0.5;
        blur += texture(texture0, fragTexCoord - vec2(off.x, 0.0)).rgb * weights[i] * 0.5;
        blur += texture(texture0, fragTexCoord + vec2(0.0, off.y)).rgb * weights[i] * 0.5;
        blur += texture(texture0, fragTexCoord - vec2(0.0, off.y)).rgb * weights[i] * 0.5;
    }

    vec3 bright = max(blur - vec3(0.18), vec3(0.0));
    vec3 color = base.rgb + bright * 0.45;

    if (u_cursor.z > 0.0 && u_cursor.w > 0.0) {
        vec2 curCenter = u_cursor.xy + u_cursor.zw * 0.5;
        float d = length(px - curCenter);
        float pulse = 0.85 + 0.15 * sin(u_time * 4.0);
        float aura = exp(-d * 0.015) * 0.18 * pulse;
        color += vec3(0.35, 0.70, 1.0) * aura;
    }

    vec2 uvNorm = fragTexCoord * 2.0 - 1.0;
    float vignette = clamp(1.0 - dot(uvNorm, uvNorm) * 0.15, 0.0, 1.0);
    color *= vignette;

    finalColor = vec4(color, base.a) * colDiffuse * fragColor;
}
